package chat

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"inventaris-kantor.local/internal/chat/store"
	"inventaris-kantor.local/internal/contract"
	"inventaris-kantor.local/internal/platform"
)

const (
	TypeDM       = "dm"
	TypeDivision = "division"
	TypeCross    = "cross"

	ActionConversationCreated = "conversation.created"
	ActionMemberAdded         = "conversation.member_added"
	ActionMemberRemoved       = "conversation.member_removed"

	NotificationMention = "mention"

	MaxBodyLength = 4000
	MaxPageSize   = 50
	maxNameLength = 100
)

var (
	errDefaultChannel = platform.NewError(http.StatusForbidden, "forbidden", "Anggota channel divisi otomatis diatur sistem.")
	errDirectMessage  = platform.NewError(http.StatusForbidden, "forbidden", "Anggota DM tidak bisa diubah.")

	mentionPattern = regexp.MustCompile(`<@([0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12})>`)
)

type TxAuditor interface {
	LogTx(ctx context.Context, tx pgx.Tx, actorID *uuid.UUID, action, targetType, targetID string, detail any) error
}

type Service struct {
	pool      *pgxpool.Pool
	q         *store.Queries
	publisher contract.Publisher
	notifier  contract.Notifier
	audit     TxAuditor
}

var (
	_ contract.Messenger        = (*Service)(nil)
	_ contract.DivisionChannels = (*Service)(nil)
)

func NewService(pool *pgxpool.Pool, publisher contract.Publisher, notifier contract.Notifier, audit TxAuditor) *Service {
	return &Service{pool: pool, q: store.New(pool), publisher: publisher, notifier: notifier, audit: audit}
}

type Conversation struct {
	ID                uuid.UUID   `json:"id"`
	Type              string      `json:"type"`
	Name              *string     `json:"name"`
	DivisionID        *uuid.UUID  `json:"division_id"`
	IsDefault         bool        `json:"is_default"`
	MemberIDs         []uuid.UUID `json:"member_ids"`
	LastReadMessageID *int64      `json:"last_read_message_id"`
	LastMessageID     *int64      `json:"last_message_id"`
	UnreadCount       int64       `json:"unread_count"`
	CreatedAt         time.Time   `json:"created_at"`
}

type FileRef struct {
	ID           uuid.UUID `json:"id"`
	OriginalName string    `json:"original_name"`
	SizeBytes    int64     `json:"size_bytes"`
}

type Message struct {
	ID             int64     `json:"id"`
	ConversationID uuid.UUID `json:"conversation_id"`
	SenderID       uuid.UUID `json:"sender_id"`
	Body           string    `json:"body"`
	ReplyTo        *int64    `json:"reply_to"`
	ClientMsgID    uuid.UUID `json:"client_msg_id"`
	Files          []FileRef `json:"files"`
	CreatedAt      time.Time `json:"created_at"`
}

type MessagePage struct {
	Items      []Message `json:"items"`
	NextBefore *int64    `json:"next_before"`
}

type ReadState struct {
	ConversationID    uuid.UUID `json:"conversation_id"`
	UserID            uuid.UUID `json:"user_id"`
	LastReadMessageID *int64    `json:"last_read_message_id"`
}

type typingData struct {
	ConversationID uuid.UUID `json:"conversation_id"`
	UserID         uuid.UUID `json:"user_id"`
}

type mentionPayload struct {
	ConversationID uuid.UUID `json:"conversation_id"`
	MessageID      int64     `json:"message_id"`
	SenderID       uuid.UUID `json:"sender_id"`
}

func (s *Service) ListConversations(ctx context.Context, actor contract.Actor) ([]Conversation, error) {
	rows, err := s.q.ListConversationsForUser(ctx, store.ListConversationsForUserParams{UserID: actor.ID})
	if err != nil {
		return nil, fmt.Errorf("list conversations: %w", err)
	}
	memberRows, err := s.q.ListMembersOfUserConversations(ctx, actor.ID)
	if err != nil {
		return nil, fmt.Errorf("list conversation members: %w", err)
	}
	members := make(map[uuid.UUID][]uuid.UUID, len(rows))
	for _, m := range memberRows {
		members[m.ConversationID] = append(members[m.ConversationID], m.UserID)
	}
	out := make([]Conversation, 0, len(rows))
	for _, row := range rows {
		out = append(out, conversationFromRow(row, members[row.ID]))
	}
	return out, nil
}

func (s *Service) conversationFor(ctx context.Context, q *store.Queries, userID, conversationID uuid.UUID) (Conversation, error) {
	rows, err := q.ListConversationsForUser(ctx, store.ListConversationsForUserParams{UserID: userID, ConversationID: &conversationID})
	if err != nil {
		return Conversation{}, fmt.Errorf("get conversation: %w", err)
	}
	if len(rows) == 0 {
		return Conversation{}, platform.ErrNotFound
	}
	members, err := q.ListMemberIDs(ctx, conversationID)
	if err != nil {
		return Conversation{}, fmt.Errorf("list members: %w", err)
	}
	return conversationFromRow(rows[0], members), nil
}

func conversationFromRow(row store.ListConversationsForUserRow, members []uuid.UUID) Conversation {
	c := Conversation{
		ID:                row.ID,
		Type:              row.Type,
		Name:              row.Name,
		DivisionID:        row.DivisionID,
		IsDefault:         row.IsDefault,
		MemberIDs:         nonNilIDs(members),
		LastReadMessageID: row.LastReadMessageID,
		UnreadCount:       row.UnreadCount,
		CreatedAt:         row.CreatedAt.UTC(),
	}
	if row.LastMessageID > 0 {
		last := row.LastMessageID
		c.LastMessageID = &last
	}
	return c
}

func nonNilIDs(ids []uuid.UUID) []uuid.UUID {
	if ids == nil {
		return []uuid.UUID{}
	}
	return ids
}

type CreateConversationInput struct {
	Type      string      `json:"type"`
	UserID    *uuid.UUID  `json:"user_id"`
	Name      *string     `json:"name"`
	MemberIDs []uuid.UUID `json:"member_ids"`
}

func (s *Service) CreateConversation(ctx context.Context, actor contract.Actor, in CreateConversationInput) (Conversation, bool, error) {
	switch in.Type {
	case TypeDM:
		return s.createDM(ctx, actor, in)
	case TypeDivision, TypeCross:
		conv, err := s.createChannel(ctx, actor, in)
		return conv, err == nil, err
	default:
		return Conversation{}, false, platform.Validation("Tipe percakapan harus dm, division, atau cross.")
	}
}

func (s *Service) createDM(ctx context.Context, actor contract.Actor, in CreateConversationInput) (Conversation, bool, error) {
	if in.Name != nil || in.MemberIDs != nil {
		return Conversation{}, false, platform.Validation("DM hanya memakai field user_id.")
	}
	if in.UserID == nil || *in.UserID == uuid.Nil {
		return Conversation{}, false, platform.Validation("user_id wajib diisi.")
	}
	var conv Conversation
	var created bool
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		id, isNew, err := ensureDM(ctx, q, actor.ID, *in.UserID)
		if err != nil {
			return err
		}
		created = isNew
		conv, err = s.conversationFor(ctx, q, actor.ID, id)
		return err
	})
	if err != nil {
		return Conversation{}, false, fmt.Errorf("create dm: %w", err)
	}
	return conv, created, nil
}

func (s *Service) createChannel(ctx context.Context, actor contract.Actor, in CreateConversationInput) (Conversation, error) {
	if err := requireChannelCreator(actor, in.Type); err != nil {
		return Conversation{}, err
	}
	if in.UserID != nil {
		return Conversation{}, platform.Validation("Channel tidak memakai field user_id.")
	}
	if in.Name == nil {
		return Conversation{}, platform.Validation("Nama channel wajib diisi.")
	}
	name, err := cleanName(*in.Name)
	if err != nil {
		return Conversation{}, err
	}
	memberIDs := uniqueIDs(in.MemberIDs)
	if in.Type == TypeCross && actor.Role == contract.RoleHead && !slices.Contains(memberIDs, actor.ID) {
		memberIDs = append(memberIDs, actor.ID)
	}

	var conv Conversation
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		users, err := loadActiveUsers(ctx, q, memberIDs)
		if err != nil {
			return err
		}
		var divisionID *uuid.UUID
		if in.Type == TypeDivision {
			divisionID, err = channelDivision(actor, users)
			if err != nil {
				return err
			}
			for _, u := range users {
				if !canJoinDivisionChannel(u, *divisionID) {
					return platform.Validation("Anggota channel divisi harus dari divisi itu.")
				}
			}
		}
		row, err := q.InsertConversation(ctx, store.InsertConversationParams{
			ID:         uuid.New(),
			Type:       in.Type,
			Name:       &name,
			DivisionID: divisionID,
		})
		if err != nil {
			return fmt.Errorf("insert conversation: %w", err)
		}
		for _, id := range memberIDs {
			if _, err := q.AddMember(ctx, store.AddMemberParams{ConversationID: row.ID, UserID: id}); err != nil {
				return fmt.Errorf("add member: %w", err)
			}
		}
		slices.SortFunc(memberIDs, compareIDs)
		detail := map[string]any{"type": row.Type, "name": name, "division_id": row.DivisionID, "member_ids": nonNilIDs(memberIDs)}
		if err := s.audit.LogTx(ctx, tx, &actor.ID, ActionConversationCreated, "conversation", row.ID.String(), detail); err != nil {
			return err
		}
		conv = Conversation{
			ID:         row.ID,
			Type:       row.Type,
			Name:       row.Name,
			DivisionID: row.DivisionID,
			IsDefault:  row.IsDefault,
			MemberIDs:  nonNilIDs(memberIDs),
			CreatedAt:  row.CreatedAt.UTC(),
		}
		return nil
	})
	if err != nil {
		return Conversation{}, fmt.Errorf("create channel: %w", err)
	}
	return conv, nil
}

func requireChannelCreator(actor contract.Actor, convType string) error {
	switch actor.Role {
	case contract.RoleAdmin:
		return nil
	case contract.RoleHead:
		if convType == TypeDivision && actor.DivisionID == nil {
			return platform.ErrForbidden
		}
		return nil
	default:
		return platform.ErrForbidden
	}
}

func channelDivision(actor contract.Actor, users []store.GetUsersRow) (*uuid.UUID, error) {
	if actor.Role == contract.RoleHead {
		return actor.DivisionID, nil
	}
	var divisionID *uuid.UUID
	for _, u := range users {
		if u.Role == contract.RoleAdmin || u.DivisionID == nil {
			continue
		}
		if divisionID != nil && *divisionID != *u.DivisionID {
			return nil, platform.Validation("Anggota channel divisi harus dari satu divisi.")
		}
		divisionID = u.DivisionID
	}
	if divisionID == nil {
		return nil, platform.Validation("Pilih minimal satu anggota dari divisi channel ini.")
	}
	return divisionID, nil
}

func canJoinDivisionChannel(u store.GetUsersRow, divisionID uuid.UUID) bool {
	if u.Role == contract.RoleAdmin {
		return true
	}
	return u.DivisionID != nil && *u.DivisionID == divisionID
}

func loadActiveUsers(ctx context.Context, q *store.Queries, ids []uuid.UUID) ([]store.GetUsersRow, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := q.GetUsers(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("load users: %w", err)
	}
	if len(rows) != len(ids) {
		return nil, platform.Validation("User tidak ditemukan.")
	}
	for _, u := range rows {
		if !u.IsActive {
			return nil, platform.Validation("User tidak aktif.")
		}
	}
	return rows, nil
}

func uniqueIDs(ids []uuid.UUID) []uuid.UUID {
	out := make([]uuid.UUID, 0, len(ids))
	seen := make(map[uuid.UUID]struct{}, len(ids))
	for _, id := range ids {
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

func compareIDs(a, b uuid.UUID) int {
	return strings.Compare(a.String(), b.String())
}

func cleanName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", platform.Validation("Nama channel wajib diisi.")
	}
	if utf8.RuneCountInString(name) > maxNameLength {
		return "", platform.Validation(fmt.Sprintf("Nama channel maksimal %d karakter.", maxNameLength))
	}
	return name, nil
}

func (s *Service) AddMember(ctx context.Context, actor contract.Actor, conversationID, userID uuid.UUID) error {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		conv, err := s.authorizeManage(ctx, q, actor, conversationID)
		if err != nil {
			return err
		}
		users, err := loadActiveUsers(ctx, q, []uuid.UUID{userID})
		if err != nil {
			return err
		}
		if conv.Type == TypeDivision && conv.DivisionID != nil {
			for _, u := range users {
				if !canJoinDivisionChannel(u, *conv.DivisionID) {
					return platform.Validation("Anggota channel divisi harus dari divisi itu.")
				}
			}
		}
		n, err := q.AddMember(ctx, store.AddMemberParams{ConversationID: conversationID, UserID: userID})
		if err != nil {
			return fmt.Errorf("add member: %w", err)
		}
		if n == 0 {
			return nil
		}
		return s.audit.LogTx(ctx, tx, &actor.ID, ActionMemberAdded, "conversation", conversationID.String(), map[string]uuid.UUID{"user_id": userID})
	})
	if err != nil {
		return fmt.Errorf("add conversation member: %w", err)
	}
	return nil
}

func (s *Service) RemoveMember(ctx context.Context, actor contract.Actor, conversationID, userID uuid.UUID) error {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if _, err := s.authorizeManage(ctx, q, actor, conversationID); err != nil {
			return err
		}
		n, err := q.RemoveMember(ctx, store.RemoveMemberParams{ConversationID: conversationID, UserID: userID})
		if err != nil {
			return fmt.Errorf("remove member: %w", err)
		}
		if n == 0 {
			return platform.ErrNotFound
		}
		return s.audit.LogTx(ctx, tx, &actor.ID, ActionMemberRemoved, "conversation", conversationID.String(), map[string]uuid.UUID{"user_id": userID})
	})
	if err != nil {
		return fmt.Errorf("remove conversation member: %w", err)
	}
	return nil
}

func (s *Service) authorizeManage(ctx context.Context, q *store.Queries, actor contract.Actor, conversationID uuid.UUID) (store.GetConversationRow, error) {
	conv, err := q.GetConversation(ctx, conversationID)
	if errors.Is(err, pgx.ErrNoRows) {
		return conv, platform.ErrNotFound
	}
	if err != nil {
		return conv, fmt.Errorf("get conversation: %w", err)
	}
	isMember, err := q.IsMember(ctx, store.IsMemberParams{ConversationID: conversationID, UserID: actor.ID})
	if err != nil {
		return conv, fmt.Errorf("check membership: %w", err)
	}
	if conv.Type == TypeDM {
		if isMember {
			return conv, errDirectMessage
		}
		return conv, platform.ErrNotFound
	}
	canManage := actor.Role == contract.RoleAdmin ||
		(conv.Type == TypeDivision && actor.Role == contract.RoleHead && sameID(actor.DivisionID, conv.DivisionID))
	if !isMember && !canManage {
		return conv, platform.ErrNotFound
	}
	if conv.IsDefault {
		return conv, errDefaultChannel
	}
	if !canManage {
		return conv, platform.ErrForbidden
	}
	return conv, nil
}

func sameID(a, b *uuid.UUID) bool {
	return a != nil && b != nil && *a == *b
}

func (s *Service) ListMessages(ctx context.Context, actor contract.Actor, conversationID uuid.UUID, beforeParam, afterParam, limitParam string) (MessagePage, error) {
	before, err := parseCursor(beforeParam, "before")
	if err != nil {
		return MessagePage{}, err
	}
	after, err := parseCursor(afterParam, "after")
	if err != nil {
		return MessagePage{}, err
	}
	if before != nil && after != nil {
		return MessagePage{}, platform.Validation("Gunakan before atau after, tidak keduanya.")
	}
	limit := MaxPageSize
	if limitParam != "" {
		v, err := strconv.Atoi(limitParam)
		if err != nil || v < 1 || v > MaxPageSize {
			return MessagePage{}, platform.Validation(fmt.Sprintf("Parameter limit harus 1 sampai %d.", MaxPageSize))
		}
		limit = v
	}

	isMember, err := s.q.IsMember(ctx, store.IsMemberParams{ConversationID: conversationID, UserID: actor.ID})
	if err != nil {
		return MessagePage{}, fmt.Errorf("check membership: %w", err)
	}
	if !isMember {
		return MessagePage{}, platform.ErrNotFound
	}

	fetch := int32(limit + 1)
	var rows []store.Message
	switch {
	case after != nil:
		rows, err = s.q.ListMessagesAfter(ctx, store.ListMessagesAfterParams{ConversationID: conversationID, After: *after, RowLimit: int32(limit)})
	case before != nil:
		rows, err = s.q.ListMessagesBefore(ctx, store.ListMessagesBeforeParams{ConversationID: conversationID, Before: *before, RowLimit: fetch})
	default:
		rows, err = s.q.ListLatestMessages(ctx, store.ListLatestMessagesParams{ConversationID: conversationID, RowLimit: fetch})
	}
	if err != nil {
		return MessagePage{}, fmt.Errorf("list messages: %w", err)
	}

	var page MessagePage
	if after == nil {
		if len(rows) > limit {
			rows = rows[:limit]
			oldest := rows[limit-1].ID
			page.NextBefore = &oldest
		}
		slices.Reverse(rows)
	}
	page.Items, err = s.messagesWithFiles(ctx, s.q, rows)
	if err != nil {
		return MessagePage{}, err
	}
	return page, nil
}

func parseCursor(raw, name string) (*int64, error) {
	if raw == "" {
		return nil, nil
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v < 0 {
		return nil, platform.Validation(fmt.Sprintf("Parameter %s harus bilangan bulat positif.", name))
	}
	return &v, nil
}

func (s *Service) messagesWithFiles(ctx context.Context, q *store.Queries, rows []store.Message) ([]Message, error) {
	out := make([]Message, 0, len(rows))
	if len(rows) == 0 {
		return out, nil
	}
	ids := make([]int64, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	fileRows, err := q.ListMessageFiles(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("list message files: %w", err)
	}
	files := make(map[int64][]FileRef, len(fileRows))
	for _, f := range fileRows {
		files[f.MessageID] = append(files[f.MessageID], FileRef{ID: f.ID, OriginalName: f.OriginalName, SizeBytes: f.SizeBytes})
	}
	for _, row := range rows {
		m := Message{
			ID:             row.ID,
			ConversationID: row.ConversationID,
			SenderID:       row.SenderID,
			ReplyTo:        row.ReplyTo,
			ClientMsgID:    row.ClientMsgID,
			Files:          files[row.ID],
			CreatedAt:      row.CreatedAt.UTC(),
		}
		if row.Body != nil {
			m.Body = *row.Body
		}
		if m.Files == nil {
			m.Files = []FileRef{}
		}
		out = append(out, m)
	}
	return out, nil
}

type SendMessageInput struct {
	ClientMsgID uuid.UUID `json:"client_msg_id"`
	Body        string    `json:"body"`
	ReplyTo     *int64    `json:"reply_to"`
}

func (s *Service) SendMessage(ctx context.Context, actor contract.Actor, conversationID uuid.UUID, in SendMessageInput) (Message, bool, error) {
	if err := checkBody(in.Body); err != nil {
		return Message{}, false, err
	}
	if strings.TrimSpace(in.Body) == "" {
		return Message{}, false, platform.Validation("Pesan tidak boleh kosong.")
	}
	var id int64
	var created bool
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		id, created, err = postMessage(ctx, s.q.WithTx(tx), contract.NewMessage{
			ConversationID: conversationID,
			SenderID:       actor.ID,
			ClientMsgID:    in.ClientMsgID,
			Body:           in.Body,
		}, in.ReplyTo)
		return err
	})
	if err != nil {
		return Message{}, false, fmt.Errorf("send message: %w", err)
	}
	if !created {
		msg, err := s.loadMessage(ctx, id)
		return msg, false, err
	}
	msg, members, err := s.broadcast(ctx, id)
	if err != nil {
		return Message{}, false, err
	}
	if err := s.notifyMentions(ctx, msg, members); err != nil {
		slog.ErrorContext(ctx, "notify mentions", "message_id", id, "error", err)
	}
	return msg, true, nil
}

func checkBody(body string) error {
	if !utf8.ValidString(body) || strings.ContainsRune(body, 0) {
		return platform.Validation("Isi pesan mengandung karakter tidak valid.")
	}
	if utf8.RuneCountInString(body) > MaxBodyLength {
		return platform.Validation(fmt.Sprintf("Pesan maksimal %d karakter.", MaxBodyLength))
	}
	return nil
}

func postMessage(ctx context.Context, q *store.Queries, m contract.NewMessage, replyTo *int64) (int64, bool, error) {
	if m.ClientMsgID == uuid.Nil {
		return 0, false, platform.Validation("client_msg_id wajib diisi.")
	}
	if _, err := q.LockConversation(ctx, m.ConversationID); errors.Is(err, pgx.ErrNoRows) {
		return 0, false, platform.ErrNotFound
	} else if err != nil {
		return 0, false, fmt.Errorf("lock conversation: %w", err)
	}
	ok, err := q.CanPost(ctx, store.CanPostParams{ConversationID: m.ConversationID, UserID: m.SenderID})
	if err != nil {
		return 0, false, fmt.Errorf("check membership: %w", err)
	}
	if !ok {
		return 0, false, platform.ErrNotFound
	}
	existing := store.GetMessageIDByClientIDParams{SenderID: m.SenderID, ConversationID: m.ConversationID, ClientMsgID: m.ClientMsgID}
	id, err := q.GetMessageIDByClientID(ctx, existing)
	if err == nil {
		return id, false, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return 0, false, fmt.Errorf("find message by client id: %w", err)
	}
	if replyTo != nil {
		inConv, err := q.MessageInConversation(ctx, store.MessageInConversationParams{ID: *replyTo, ConversationID: m.ConversationID})
		if err != nil {
			return 0, false, fmt.Errorf("check reply target: %w", err)
		}
		if !inConv {
			return 0, false, platform.Validation("Pesan yang dibalas tidak ada di percakapan ini.")
		}
	}
	var body *string
	if m.Body != "" {
		body = &m.Body
	}
	id, err = q.InsertMessage(ctx, store.InsertMessageParams{
		ConversationID: m.ConversationID,
		SenderID:       m.SenderID,
		ReplyTo:        replyTo,
		Body:           body,
		ClientMsgID:    m.ClientMsgID,
	})
	if err != nil {
		return 0, false, fmt.Errorf("insert message: %w", err)
	}
	return id, true, nil
}

func (s *Service) loadMessage(ctx context.Context, id int64) (Message, error) {
	row, err := s.q.GetMessage(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Message{}, platform.ErrNotFound
	}
	if err != nil {
		return Message{}, fmt.Errorf("get message: %w", err)
	}
	msgs, err := s.messagesWithFiles(ctx, s.q, []store.Message{row})
	if err != nil {
		return Message{}, err
	}
	return msgs[0], nil
}

func (s *Service) broadcast(ctx context.Context, id int64) (Message, []uuid.UUID, error) {
	msg, err := s.loadMessage(ctx, id)
	if err != nil {
		return Message{}, nil, fmt.Errorf("announce message %d: %w", id, err)
	}
	members, err := s.q.ListMemberIDs(ctx, msg.ConversationID)
	if err != nil {
		return Message{}, nil, fmt.Errorf("announce message %d: list members: %w", id, err)
	}
	s.publisher.ToUsers(ctx, members, EventMessageNew, msg)
	return msg, members, nil
}

func (s *Service) notifyMentions(ctx context.Context, msg Message, members []uuid.UUID) error {
	targets := mentionedMembers(msg.Body, members, msg.SenderID)
	if len(targets) == 0 {
		return nil
	}
	payload := mentionPayload{ConversationID: msg.ConversationID, MessageID: msg.ID, SenderID: msg.SenderID}
	if err := s.notifier.Notify(ctx, targets, NotificationMention, payload); err != nil {
		return fmt.Errorf("notify mention for message %d: %w", msg.ID, err)
	}
	return nil
}

func mentionedMembers(body string, members []uuid.UUID, senderID uuid.UUID) []uuid.UUID {
	var out []uuid.UUID
	for _, match := range mentionPattern.FindAllStringSubmatch(body, -1) {
		id, err := uuid.Parse(match[1])
		if err != nil {
			continue
		}
		if id == senderID || !slices.Contains(members, id) || slices.Contains(out, id) {
			continue
		}
		out = append(out, id)
	}
	return out
}

func (s *Service) MarkRead(ctx context.Context, actor contract.Actor, conversationID uuid.UUID, messageID int64) (ReadState, error) {
	isMember, err := s.q.IsMember(ctx, store.IsMemberParams{ConversationID: conversationID, UserID: actor.ID})
	if err != nil {
		return ReadState{}, fmt.Errorf("check membership: %w", err)
	}
	if !isMember {
		return ReadState{}, platform.ErrNotFound
	}
	if messageID <= 0 {
		return ReadState{}, platform.Validation("last_read_message_id wajib diisi.")
	}
	inConv, err := s.q.MessageInConversation(ctx, store.MessageInConversationParams{ID: messageID, ConversationID: conversationID})
	if err != nil {
		return ReadState{}, fmt.Errorf("check message: %w", err)
	}
	if !inConv {
		return ReadState{}, platform.Validation("Pesan tidak ada di percakapan ini.")
	}
	state := ReadState{ConversationID: conversationID, UserID: actor.ID}
	advanced, err := s.q.AdvanceLastRead(ctx, store.AdvanceLastReadParams{MessageID: messageID, ConversationID: conversationID, UserID: actor.ID})
	if errors.Is(err, pgx.ErrNoRows) {
		current, err := s.q.GetLastRead(ctx, store.GetLastReadParams{ConversationID: conversationID, UserID: actor.ID})
		if errors.Is(err, pgx.ErrNoRows) {
			return ReadState{}, platform.ErrNotFound
		}
		if err != nil {
			return ReadState{}, fmt.Errorf("get last read: %w", err)
		}
		state.LastReadMessageID = current
		return state, nil
	}
	if err != nil {
		return ReadState{}, fmt.Errorf("advance last read: %w", err)
	}
	state.LastReadMessageID = advanced
	members, err := s.q.ListMemberIDs(ctx, conversationID)
	if err != nil {
		return ReadState{}, fmt.Errorf("list members: %w", err)
	}
	s.publisher.ToUsers(ctx, members, EventMessageRead, state)
	return state, nil
}

func (s *Service) Typing(ctx context.Context, userID, conversationID uuid.UUID) error {
	ok, err := s.CanPost(ctx, userID, conversationID)
	if err != nil {
		return err
	}
	if !ok {
		return nil
	}
	members, err := s.q.ListMemberIDs(ctx, conversationID)
	if err != nil {
		return fmt.Errorf("list members: %w", err)
	}
	recipients := slices.DeleteFunc(members, func(id uuid.UUID) bool { return id == userID })
	s.publisher.ToUsers(ctx, recipients, EventTyping, typingData{ConversationID: conversationID, UserID: userID})
	return nil
}

func (s *Service) EnsureDM(ctx context.Context, tx pgx.Tx, a, b uuid.UUID) (uuid.UUID, error) {
	id, _, err := ensureDM(ctx, s.q.WithTx(tx), a, b)
	if err != nil {
		return uuid.Nil, fmt.Errorf("ensure dm: %w", err)
	}
	return id, nil
}

func ensureDM(ctx context.Context, q *store.Queries, a, b uuid.UUID) (uuid.UUID, bool, error) {
	if a == b {
		return uuid.Nil, false, platform.Validation("Tidak bisa memulai DM dengan diri sendiri.")
	}
	if _, err := loadActiveUsers(ctx, q, []uuid.UUID{a, b}); err != nil {
		return uuid.Nil, false, err
	}
	key := dmKey(a, b)
	created := true
	id, err := q.InsertDM(ctx, store.InsertDMParams{ID: uuid.New(), DmKey: &key})
	if errors.Is(err, pgx.ErrNoRows) {
		created = false
		id, err = q.GetDMByKey(ctx, &key)
	}
	if err != nil {
		return uuid.Nil, false, fmt.Errorf("upsert dm: %w", err)
	}
	for _, userID := range []uuid.UUID{a, b} {
		if _, err := q.AddMember(ctx, store.AddMemberParams{ConversationID: id, UserID: userID}); err != nil {
			return uuid.Nil, false, fmt.Errorf("add dm member: %w", err)
		}
	}
	return id, created, nil
}

func dmKey(a, b uuid.UUID) string {
	x, y := a.String(), b.String()
	if y < x {
		x, y = y, x
	}
	return x + ":" + y
}

func (s *Service) CanPost(ctx context.Context, userID, conversationID uuid.UUID) (bool, error) {
	ok, err := s.q.CanPost(ctx, store.CanPostParams{ConversationID: conversationID, UserID: userID})
	if err != nil {
		return false, fmt.Errorf("check can post: %w", err)
	}
	return ok, nil
}

func (s *Service) PostMessage(ctx context.Context, tx pgx.Tx, m contract.NewMessage) (int64, bool, error) {
	if err := checkBody(m.Body); err != nil {
		return 0, false, err
	}
	id, created, err := postMessage(ctx, s.q.WithTx(tx), m, nil)
	if err != nil {
		return 0, false, fmt.Errorf("post message: %w", err)
	}
	return id, created, nil
}

func (s *Service) Announce(ctx context.Context, messageID int64) error {
	msg, members, err := s.broadcast(ctx, messageID)
	if err != nil {
		return err
	}
	return s.notifyMentions(ctx, msg, members)
}

func (s *Service) EnsureChannel(ctx context.Context, tx pgx.Tx, divisionID uuid.UUID, name string) error {
	if err := ensureDefaultChannel(ctx, s.q.WithTx(tx), divisionID, name); err != nil {
		return fmt.Errorf("ensure division channel: %w", err)
	}
	return nil
}

func ensureDefaultChannel(ctx context.Context, q *store.Queries, divisionID uuid.UUID, name string) error {
	if err := q.InsertDefaultChannel(ctx, store.InsertDefaultChannelParams{ID: uuid.New(), Name: &name, DivisionID: &divisionID}); err != nil {
		return fmt.Errorf("insert default channel: %w", err)
	}
	if err := q.RenameDefaultChannel(ctx, store.RenameDefaultChannelParams{Name: &name, DivisionID: &divisionID}); err != nil {
		return fmt.Errorf("rename default channel: %w", err)
	}
	return nil
}

func (s *Service) SyncMember(ctx context.Context, tx pgx.Tx, userID uuid.UUID, divisionID *uuid.UUID) error {
	q := s.q.WithTx(tx)
	if err := q.RemoveFromOtherDivisionChannels(ctx, store.RemoveFromOtherDivisionChannelsParams{UserID: userID, DivisionID: divisionID}); err != nil {
		return fmt.Errorf("sync member: leave division channels: %w", err)
	}
	if divisionID == nil {
		return nil
	}
	exists, err := q.DefaultChannelExists(ctx, divisionID)
	if err != nil {
		return fmt.Errorf("sync member: check default channel: %w", err)
	}
	if !exists {
		name, err := q.GetDivisionName(ctx, *divisionID)
		if err != nil {
			return fmt.Errorf("sync member: get division: %w", err)
		}
		if err := ensureDefaultChannel(ctx, q, *divisionID, name); err != nil {
			return fmt.Errorf("sync member: %w", err)
		}
	}
	if err := q.AddToDefaultChannel(ctx, store.AddToDefaultChannelParams{UserID: userID, DivisionID: divisionID}); err != nil {
		return fmt.Errorf("sync member: join default channel: %w", err)
	}
	return nil
}
