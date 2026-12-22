# Pembagian kerja sub-agent

Sesi utama bertindak sebagai **orkestrator**: memanggil sub-agent, menyambungkan hasilnya, dan commit. Definisi sub-agent ada di `.claude/agents/`.

## Siapa mengerjakan apa

| Sub-agent | Folder miliknya | Tabel yang ditulis | Endpoint |
| --- | --- | --- | --- |
| `backend-fondasi` | `cmd`, `internal/{contract,platform,auth,org,audit}`, `migrations`, `go.mod`, `sqlc.yaml`, `.golangci.yml`, `scripts` | divisions, users, sessions, audit_logs | `/auth`, `/me`, `/users`, `/divisions`, `/audit-logs` |
| `backend-chat` | `internal/chat` | conversations, conversation_members, messages | `/conversations`, `/ws` |
| `backend-file` | `internal/file` | files, message_files, file_recipients, file_downloads, task_files | `/files` |
| `backend-tugas` | `internal/{task,notify}` | tasks, task_assignees, task_comments, task_history, notifications | `/tasks`, `/notifications` |
| `frontend` | `web` | | |
| `devops-desktop` | `desktop`, `deploy` | | |
| `reviewer-keamanan` | tidak mengubah file | | |

Modul boleh **membaca** tabel modul lain lewat query miliknya. Menulis hanya oleh pemilik tabel.

## Urutan

| Gelombang | Sub-agent | Jalan | Syarat lanjut |
| --- | --- | --- | --- |
| 1 | `backend-fondasi` | sendiri | Build lolos, migrasi jalan, kontrak dan stub ada |
| 2 | `backend-chat`, `backend-file`, `backend-tugas`, `frontend` | paralel | Test tiap folder lolos |
| 3 | orkestrator, lalu `reviewer-keamanan` | berurutan | Stub diganti, `go test ./...` lolos, temuan beres |
| 4 | `devops-desktop`, lalu `reviewer-keamanan` | berurutan | Deploy dan installer berhasil |

Urutan ini menggantikan urutan fase di [10-roadmap.md](10-roadmap.md) saat memakai sub-agent. Kriteria selesai di roadmap tetap berlaku.

## Kontrak antar modul

Dibuat `backend-fondasi` di `internal/contract` sebelum gelombang 2, beserta stub untuk tiap interface.

```go
type Actor struct {
	ID         uuid.UUID
	DivisionID *uuid.UUID
	Role       string
	SessionID  uuid.UUID
}

type Publisher interface {
	ToUsers(ctx context.Context, userIDs []uuid.UUID, eventType string, data any)
	Disconnect(userID uuid.UUID)
	DisconnectSession(sessionID uuid.UUID)
}

type Messenger interface {
	EnsureDM(ctx context.Context, tx pgx.Tx, a, b uuid.UUID) (uuid.UUID, error)
	CanPost(ctx context.Context, userID, conversationID uuid.UUID) (bool, error)
	PostMessage(ctx context.Context, tx pgx.Tx, m NewMessage) (id int64, created bool, err error)
	Announce(ctx context.Context, messageID int64) error
}

type NewMessage struct {
	ConversationID, SenderID, ClientMsgID uuid.UUID
	Body                                  string
}

type DivisionChannels interface {
	EnsureChannel(ctx context.Context, tx pgx.Tx, divisionID uuid.UUID, name string) (conversationID uuid.UUID, err error)
	SyncMember(ctx context.Context, tx pgx.Tx, userID uuid.UUID, divisionID *uuid.UUID) (changed []uuid.UUID, err error)
	AnnounceChanged(ctx context.Context, conversationIDs, alsoNotify []uuid.UUID)
}

type DivisionChange struct {
	UserID         uuid.UUID
	FromDivisionID *uuid.UUID
	ToDivisionID   *uuid.UUID
	ActorID        uuid.UUID
}

type EmployeeMutations interface {
	RecordDivisionChange(ctx context.Context, tx pgx.Tx, change DivisionChange) error
}

type ReassignedApproval struct {
	ApprovalID       uuid.UUID
	RequesterID      uuid.UUID
	FormerApproverID uuid.UUID
	ActorID          uuid.UUID
	ApproverIDs      []uuid.UUID
}

type ApprovalReassigner interface {
	ReassignTx(ctx context.Context, tx pgx.Tx, userID, actorID uuid.UUID) ([]ReassignedApproval, error)
	AnnounceReassigned(ctx context.Context, reassigned []ReassignedApproval)
}

type Notifier interface {
	Notify(ctx context.Context, userIDs []uuid.UUID, kind string, payload any) error
	NotifyTx(ctx context.Context, tx pgx.Tx, userIDs []uuid.UUID, kind string, payload any) error
}

type TaskAccess interface {
	CanView(ctx context.Context, userID, taskID uuid.UUID) (bool, error)
}

type Auditor interface {
	Log(ctx context.Context, actorID *uuid.UUID, action, targetType, targetID string, detail any) error
	LogTx(ctx context.Context, tx pgx.Tx, actorID *uuid.UUID, action, targetType, targetID string, detail any) error
}
```

| Interface | Implementasi |
| --- | --- |
| `Publisher`, `Messenger`, `DivisionChannels` | `backend-chat` |
| `Notifier`, `TaskAccess` | `backend-tugas` |
| `Auditor` | `backend-fondasi` |
| `EmployeeMutations` | `internal/hris` |
| `ApprovalReassigner` | `internal/approval` |

`Actor.DivisionID` kosong untuk admin. `Actor.Role` berisi `admin`, `head`, atau `staff`. `Actor.SessionID` adalah sesi yang sedang dipakai. `Messenger.Announce` dan `DivisionChannels.AnnounceChanged` dipanggil setelah commit. `SyncMember` mengembalikan percakapan yang keanggotaannya berubah; `AnnounceChanged` mengirim `conversation.updated` ke anggota saat ini ditambah `alsoNotify` (misalnya user yang baru dikeluarkan). `EmployeeMutations.RecordDivisionChange` mencatat mutasi di transaksi yang memindahkan divisi; error membatalkan perpindahan. `ApprovalReassigner.ReassignTx` dipanggil setelah divisi, peran, atau status aktif user berubah, di transaksi yang sama; error membatalkan perubahan akun. `AnnounceReassigned` dipanggil setelah commit. Audit dan notifikasi yang lahir dari perubahan data memakai `LogTx` dan `NotifyTx` di transaksi yang sama.

## Aturan untuk semua sub-agent

1. Hanya ubah file di folder milikmu.
2. `AGENTS.md`, `docs/`, `internal/contract`, `migrations`, dan `go.mod` hanya diubah `backend-fondasi` atau orkestrator. Butuh perubahan? Laporkan, jangan ubah sendiri.
3. Jangan menjalankan `git commit`. Orkestrator yang commit di akhir gelombang.
4. Saat paralel, periksa hanya folder sendiri, misalnya `scripts/check.sh go ./internal/chat/...`.
5. Test database memakai helper dari `internal/platform` yang membuat schema terpisah per package.
6. Akhiri dengan laporan: yang selesai, hasil test, yang belum, dan permintaan perubahan kontrak.

## Cara memulai

Tulis ini di sesi utama:

```text
Kamu orkestrator. Baca AGENTS.md dan docs/12-orkestrasi.md.
Jalankan gelombang 1 dengan sub-agent backend-fondasi.
Periksa hasilnya, commit, lalu berhenti dan laporkan ke saya.
```
