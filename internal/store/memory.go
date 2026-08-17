package store

import "theater-costume/internal/model"

// MemoryStore 是线程安全由调用方（service 层）通过互斥锁保证的内存存储。
// 所有字段直接访问，不内置锁。
type MemoryStore struct {
	Costumes  map[string]*model.Costume
	Shows     map[string]*model.Show
	Damages   map[string]*model.DamageInspection
	Loans     map[string]*model.LoanRecord
	Batches   map[string]*model.WashBatch
	idCounter int
}

// NewMemoryStore 创建一个空的内存存储。
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		Costumes: make(map[string]*model.Costume),
		Shows:    make(map[string]*model.Show),
		Damages:  make(map[string]*model.DamageInspection),
		Loans:    make(map[string]*model.LoanRecord),
		Batches:  make(map[string]*model.WashBatch),
	}
}

// NextID 生成下一个自增 ID。
func (s *MemoryStore) NextID() string {
	s.idCounter++
	return intToString(s.idCounter)
}

func intToString(n int) string {
	if n == 0 {
		return "0"
	}
	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}
