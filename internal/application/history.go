package application

import (
	"io"
	"sync"
	"time"

	"kota/internal/domain"
	"kota/internal/i18n"
)

// HistoryService samples every new result into the 7-day history.
type HistoryService struct {
	mu   sync.Mutex
	h    domain.History
	repo HistoryRepo
}

func NewHistoryService(repo HistoryRepo) *HistoryService {
	return &HistoryService{h: repo.Load(), repo: repo}
}

// Record adds the samples due for this data.
func (s *HistoryService) Record(items []domain.Usage) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.h.Record(items, time.Now()) {
		s.repo.Save(s.h)
	}
}

// Charts returns what the panel charts per provider.
func (s *HistoryService) Charts(items []domain.Usage) []domain.ProviderHistory {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.h.Charts(items, time.Now())
}

// ExportCSV writes the whole history (every limit, 7 days) as CSV. The
// provider names come from items (the latest data); the header is in the
// current language.
func (s *HistoryService) ExportCSV(w io.Writer, items []domain.Usage, f domain.CSVFormat) error {
	names := map[string]string{}
	for _, u := range items {
		names[u.ID] = u.Name
	}
	head := [5]string{i18n.T("Time"), i18n.T("Provider"), i18n.T("Group"), i18n.T("Limit"), i18n.T("Used %")}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.h.CSV(w, head, names, f, time.Local)
}
