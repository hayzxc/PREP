package hris

import "time"

func (s *Service) SetNow(now time.Time) {
	s.now = func() time.Time { return now }
}
