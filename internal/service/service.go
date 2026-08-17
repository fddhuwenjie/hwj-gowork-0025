package service

import (
	"errors"
	"sort"
	"strings"
	"sync"
	"time"

	"theater-costume/internal/model"
	"theater-costume/internal/store"
)

var (
	ErrNotFound         = errors.New("记录不存在")
	ErrInvalidState     = errors.New("状态不合法")
	ErrOpenDamage       = errors.New("存在未关闭污损，不能发放")
	ErrCostumeInBatch   = errors.New("服装已在洗护批次中")
	ErrCostumeInLoan    = errors.New("服装已有活动领用记录")
	ErrFabricMismatch   = errors.New("面料或洗护方式不匹配")
	ErrBatchNotActive   = errors.New("批次非活动状态")
	ErrBatchAlreadyDone = errors.New("批次已完成或已取消")
	ErrInvalidResult    = errors.New("复检结果无效")
	ErrInvalidInput     = errors.New("输入参数无效")
	ErrShowEnded        = errors.New("演出场次已经结束")
	ErrBatchEmpty       = errors.New("洗护批次没有服装")
)

type Service struct {
	mu    sync.Mutex
	store *store.MemoryStore
	now   func() time.Time
}

func NewService(s *store.MemoryStore) *Service {
	return NewServiceWithClock(s, time.Now)
}

func NewServiceWithClock(s *store.MemoryStore, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{store: s, now: now}
}

func (s *Service) CreateCostume(name, size, role, fabric, washMethod string) (*model.Costume, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if strings.TrimSpace(name) == "" || strings.TrimSpace(size) == "" || strings.TrimSpace(role) == "" || strings.TrimSpace(fabric) == "" || strings.TrimSpace(washMethod) == "" {
		return nil, ErrInvalidInput
	}
	id := s.store.NextID()
	c := &model.Costume{
		ID:         id,
		Name:       name,
		Size:       size,
		Role:       role,
		Fabric:     fabric,
		WashMethod: washMethod,
		Status:     model.StatusAvailable,
	}
	s.store.Costumes[id] = c
	return cloneCostume(c), nil
}

func (s *Service) CreateShow(name string, startTime, endTime time.Time, venue string) (*model.Show, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if strings.TrimSpace(name) == "" || strings.TrimSpace(venue) == "" || startTime.IsZero() || !endTime.After(startTime) {
		return nil, ErrInvalidInput
	}
	id := s.store.NextID()
	sh := &model.Show{
		ID:        id,
		Name:      name,
		StartTime: startTime,
		EndTime:   endTime,
		Venue:     venue,
	}
	s.store.Shows[id] = sh
	return cloneShow(sh), nil
}

func (s *Service) LoanCostume(costumeID, showID string) (*model.LoanRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	c, ok := s.store.Costumes[costumeID]
	if !ok {
		return nil, ErrNotFound
	}
	if _, ok := s.store.Shows[showID]; !ok {
		return nil, ErrNotFound
	}
	if c.ActiveDamageID != "" {
		return nil, ErrOpenDamage
	}
	if c.Status != model.StatusAvailable {
		return nil, ErrInvalidState
	}
	if c.CurrentLoanID != "" {
		return nil, ErrCostumeInLoan
	}
	if c.CurrentBatchID != "" {
		return nil, ErrCostumeInBatch
	}

	loanID := s.store.NextID()
	now := s.now()
	loan := &model.LoanRecord{
		ID:        loanID,
		CostumeID: costumeID,
		ShowID:    showID,
		LoanTime:  now,
		Status:    "active",
	}
	s.store.Loans[loanID] = loan

	c.Status = model.StatusInUse
	c.CurrentLoanID = loanID
	return cloneLoan(loan), nil
}

func (s *Service) ReturnCostume(loanID, damageDescription string) (*model.LoanRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	loan, ok := s.store.Loans[loanID]
	if !ok {
		return nil, ErrNotFound
	}
	if loan.Status != "active" {
		return nil, ErrInvalidState
	}
	costumeID := loan.CostumeID
	c, ok := s.store.Costumes[costumeID]
	if !ok {
		return nil, ErrNotFound
	}
	if c.CurrentLoanID != loanID {
		return nil, ErrInvalidState
	}

	now := s.now()
	loan.ReturnTime = &now
	loan.Status = "returned"
	c.CurrentLoanID = ""
	c.Status = model.StatusPendingWash

	if damageDescription != "" {
		damageID := s.store.NextID()
		dam := &model.DamageInspection{
			ID:          damageID,
			CostumeID:   costumeID,
			ShowID:      loan.ShowID,
			Description: damageDescription,
			IsClosed:    false,
			CreatedAt:   now,
		}
		s.store.Damages[damageID] = dam
		c.ActiveDamageID = damageID
	}
	return cloneLoan(loan), nil
}

func (s *Service) CloseDamageInspection(damageID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	dam, ok := s.store.Damages[damageID]
	if !ok {
		return ErrNotFound
	}
	if dam.IsClosed {
		return ErrInvalidState
	}
	dam.IsClosed = true
	if c, ok := s.store.Costumes[dam.CostumeID]; ok {
		if c.ActiveDamageID == damageID {
			c.ActiveDamageID = ""
		}
	}
	return nil
}

func (s *Service) CreateWashBatch(fabric, washMethod string) (*model.WashBatch, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	id := s.store.NextID()
	b := &model.WashBatch{
		ID:         id,
		Fabric:     fabric,
		WashMethod: washMethod,
		Status:     model.BatchCreated,
		CreatedAt:  s.now(),
		Items:      []model.WashBatchItem{},
	}
	s.store.Batches[id] = b
	return cloneBatch(b), nil
}

func (s *Service) AddCostumeToBatch(batchID, costumeID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	b, ok := s.store.Batches[batchID]
	if !ok {
		return ErrNotFound
	}
	if b.Status != model.BatchCreated {
		return ErrBatchNotActive
	}
	c, ok := s.store.Costumes[costumeID]
	if !ok {
		return ErrNotFound
	}
	if c.Status != model.StatusPendingWash {
		return ErrInvalidState
	}
	if c.ActiveDamageID != "" {
		return ErrOpenDamage
	}
	if c.CurrentBatchID != "" {
		return ErrCostumeInBatch
	}
	if c.CurrentLoanID != "" {
		return ErrCostumeInLoan
	}
	if c.Fabric != b.Fabric || c.WashMethod != b.WashMethod {
		return ErrFabricMismatch
	}

	prior := c.Status
	item := model.WashBatchItem{
		BatchID:     batchID,
		CostumeID:   costumeID,
		Round:       1,
		Status:      model.ItemPending,
		PriorStatus: prior,
	}
	b.Items = append(b.Items, item)
	c.Status = model.StatusWashing
	c.CurrentBatchID = batchID
	c.PriorStatus = prior
	return nil
}

func (s *Service) ProcessBatchWashing(batchID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	b, ok := s.store.Batches[batchID]
	if !ok {
		return ErrNotFound
	}
	if b.Status != model.BatchCreated && b.Status != model.BatchInProgress {
		return ErrBatchNotActive
	}
	pending := make([]int, 0)
	for i := range b.Items {
		if b.Items[i].Status == model.ItemPending {
			c, ok := s.store.Costumes[b.Items[i].CostumeID]
			if !ok || c.CurrentBatchID != batchID {
				return ErrInvalidState
			}
			pending = append(pending, i)
		}
	}
	if len(pending) == 0 {
		if len(b.Items) == 0 {
			return ErrBatchEmpty
		}
		return ErrInvalidState
	}
	for _, i := range pending {
		b.Items[i].Status = model.ItemWashing
		s.store.Costumes[b.Items[i].CostumeID].Status = model.StatusWashing
	}
	b.Status = model.BatchInProgress
	return nil
}

func (s *Service) InspectBatch(batchID string, results map[string]bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	b, ok := s.store.Batches[batchID]
	if !ok {
		return ErrNotFound
	}
	if b.Status != model.BatchInProgress {
		return ErrBatchNotActive
	}

	latestIdx := make(map[string]int)
	for i := range b.Items {
		item := b.Items[i]
		if idx, exists := latestIdx[item.CostumeID]; !exists || b.Items[idx].Round < item.Round {
			latestIdx[item.CostumeID] = i
		}
	}

	if len(results) == 0 {
		return ErrInvalidResult
	}

	expected := make(map[string]int)
	for costumeID, idx := range latestIdx {
		item := b.Items[idx]
		if item.Status == model.ItemPassed {
			continue
		}
		if item.Status != model.ItemWashing {
			return ErrInvalidState
		}
		c, ok := s.store.Costumes[costumeID]
		if !ok || c.CurrentBatchID != batchID {
			return ErrInvalidState
		}
		expected[costumeID] = idx
	}
	if len(results) != len(expected) {
		return ErrInvalidResult
	}
	for costumeID := range results {
		if _, ok := expected[costumeID]; !ok {
			return ErrInvalidResult
		}
	}

	for costumeID, idx := range expected {
		pass := results[costumeID]
		item := &b.Items[idx]
		c := s.store.Costumes[costumeID]
		if pass {
			item.Status = model.ItemPassed
		} else {
			item.Status = model.ItemFailedRewash
			newRound := item.Round + 1
			newItem := model.WashBatchItem{
				BatchID:     batchID,
				CostumeID:   costumeID,
				Round:       newRound,
				Status:      model.ItemPending,
				PriorStatus: c.PriorStatus,
				Note:        "返洗轮次",
			}
			b.Items = append(b.Items, newItem)
			latestIdx[costumeID] = len(b.Items) - 1
			c.Status = model.StatusRewash
		}
	}

	allPassed := true
	for _, idx := range latestIdx {
		if b.Items[idx].Status != model.ItemPassed {
			allPassed = false
			break
		}
	}
	if allPassed {
		// 整批通过后统一释放全部成员。必须遍历 latestIdx（批次内每件服装的最新轮次），
		// 而非 expected（仅本轮待检服装）。跨轮次复检时，先前轮次已通过的服装不在 expected 中，
		// 但仍在批次里并占用 CurrentBatchID/状态，若漏掉它们就会出现“整批完成但部分服装仍显示洗护中”的不一致。
		for costumeID := range latestIdx {
			if c, ok := s.store.Costumes[costumeID]; ok {
				if c.CurrentBatchID == batchID {
					c.CurrentBatchID = ""
					c.PriorStatus = ""
					c.Status = model.StatusAvailable
				}
			}
		}
		b.Status = model.BatchCompleted
	}
	return nil
}

func (s *Service) CancelBatch(batchID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	b, ok := s.store.Batches[batchID]
	if !ok {
		return ErrNotFound
	}
	if b.Status == model.BatchCancelled || b.Status == model.BatchCompleted {
		return ErrBatchAlreadyDone
	}

	costumeIDs := make(map[string]bool)
	for _, item := range b.Items {
		costumeIDs[item.CostumeID] = true
	}

	for costumeID := range costumeIDs {
		c, ok := s.store.Costumes[costumeID]
		if !ok {
			continue
		}
		if c.CurrentBatchID != batchID {
			continue
		}
		if c.PriorStatus != "" {
			c.Status = c.PriorStatus
		} else {
			c.Status = model.StatusPendingWash
		}
		c.CurrentBatchID = ""
		c.PriorStatus = ""
	}
	b.Status = model.BatchCancelled
	return nil
}

func (s *Service) GetCostume(costumeID string) (*model.Costume, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	c, ok := s.store.Costumes[costumeID]
	if !ok {
		return nil, ErrNotFound
	}
	return cloneCostume(c), nil
}

func (s *Service) QueryAvailableCostumes(showID, size, role string) ([]*model.Costume, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	show, ok := s.store.Shows[showID]
	if !ok {
		return nil, ErrNotFound
	}
	if !s.now().Before(show.EndTime) {
		return nil, ErrShowEnded
	}

	var result []*model.Costume
	for _, c := range s.store.Costumes {
		if c.Status != model.StatusAvailable {
			continue
		}
		if c.ActiveDamageID != "" {
			continue
		}
		if size != "" && c.Size != size {
			continue
		}
		if role != "" && c.Role != role {
			continue
		}
		result = append(result, cloneCostume(c))
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result, nil
}

func (s *Service) GetCostumeWashHistory(costumeID string) ([]model.WashBatchItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.store.Costumes[costumeID]; !ok {
		return nil, ErrNotFound
	}

	batchIDs := make([]string, 0, len(s.store.Batches))
	for batchID := range s.store.Batches {
		batchIDs = append(batchIDs, batchID)
	}
	sort.Strings(batchIDs)
	var history []model.WashBatchItem
	for _, batchID := range batchIDs {
		batch := s.store.Batches[batchID]
		for _, item := range batch.Items {
			if item.CostumeID == costumeID {
				history = append(history, item)
			}
		}
	}
	sort.SliceStable(history, func(i, j int) bool {
		if history[i].BatchID != history[j].BatchID {
			return history[i].BatchID < history[j].BatchID
		}
		return history[i].Round < history[j].Round
	})
	return history, nil
}

func cloneCostume(c *model.Costume) *model.Costume {
	if c == nil {
		return nil
	}
	copyValue := *c
	return &copyValue
}

func cloneShow(show *model.Show) *model.Show {
	if show == nil {
		return nil
	}
	copyValue := *show
	return &copyValue
}

func cloneLoan(loan *model.LoanRecord) *model.LoanRecord {
	if loan == nil {
		return nil
	}
	copyValue := *loan
	if loan.ReturnTime != nil {
		returnTime := *loan.ReturnTime
		copyValue.ReturnTime = &returnTime
	}
	return &copyValue
}

func cloneBatch(batch *model.WashBatch) *model.WashBatch {
	if batch == nil {
		return nil
	}
	copyValue := *batch
	copyValue.Items = append([]model.WashBatchItem(nil), batch.Items...)
	return &copyValue
}
