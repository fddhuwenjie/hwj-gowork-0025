package model

import "time"

// CostumeStatus 表示服装在流转过程中的状态。
type CostumeStatus string

const (
	// StatusAvailable 可领用
	StatusAvailable CostumeStatus = "available"
	// StatusInUse 已领出
	StatusInUse CostumeStatus = "in_use"
	// StatusPendingWash 待洗护
	StatusPendingWash CostumeStatus = "pending_wash"
	// StatusWashing 洗护中
	StatusWashing CostumeStatus = "washing"
	// StatusRewash 返洗中
	StatusRewash CostumeStatus = "rewash"
)

// BatchStatus 表示洗护批次状态。
type BatchStatus string

const (
	// BatchCreated 已创建
	BatchCreated BatchStatus = "created"
	// BatchInProgress 进行中
	BatchInProgress BatchStatus = "in_progress"
	// BatchCompleted 已完成
	BatchCompleted BatchStatus = "completed"
	// BatchCancelled 已取消
	BatchCancelled BatchStatus = "cancelled"
)

// ItemStatus 表示批次内服装项的状态。
type ItemStatus string

const (
	// ItemPending 待清洗
	ItemPending ItemStatus = "pending"
	// ItemWashing 清洗中
	ItemWashing ItemStatus = "washing"
	// ItemPassed 复检合格
	ItemPassed ItemStatus = "passed"
	// ItemFailedRewash 复检不合格，需返洗
	ItemFailedRewash ItemStatus = "failed_rewash"
)

// Costume 演出服装。
type Costume struct {
	ID             string        `json:"id"`
	Name           string        `json:"name"`
	Size           string        `json:"size"`
	Role           string        `json:"role"`
	Fabric         string        `json:"fabric"`
	WashMethod     string        `json:"wash_method"`
	Status         CostumeStatus `json:"status"`
	CurrentBatchID string        `json:"current_batch_id,omitempty"`
	CurrentLoanID  string        `json:"current_loan_id,omitempty"`
	ActiveDamageID string        `json:"active_damage_id,omitempty"`
	PriorStatus    CostumeStatus `json:"prior_status,omitempty"`
}

// Show 演出场次。
type Show struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	StartTime time.Time `json:"start_time"`
	EndTime   time.Time `json:"end_time"`
	Venue     string    `json:"venue"`
}

// DamageInspection 污损检查记录。
type DamageInspection struct {
	ID          string    `json:"id"`
	CostumeID   string    `json:"costume_id"`
	ShowID      string    `json:"show_id"`
	Description string    `json:"description"`
	IsClosed    bool      `json:"is_closed"`
	CreatedAt   time.Time `json:"created_at"`
}

// LoanRecord 领用记录。
type LoanRecord struct {
	ID         string     `json:"id"`
	CostumeID  string     `json:"costume_id"`
	ShowID     string     `json:"show_id"`
	LoanTime   time.Time  `json:"loan_time"`
	ReturnTime *time.Time `json:"return_time,omitempty"`
	Status     string     `json:"status"` // active | returned
}

// WashBatch 洗护批次。
type WashBatch struct {
	ID         string          `json:"id"`
	Fabric     string          `json:"fabric"`
	WashMethod string          `json:"wash_method"`
	Status     BatchStatus     `json:"status"`
	CreatedAt  time.Time       `json:"created_at"`
	Items      []WashBatchItem `json:"items"`
}

// WashBatchItem 批次内的服装轮次记录。
type WashBatchItem struct {
	BatchID     string        `json:"batch_id"`
	CostumeID   string        `json:"costume_id"`
	Round       int           `json:"round"`
	Status      ItemStatus    `json:"status"`
	PriorStatus CostumeStatus `json:"prior_status"`
	Note        string        `json:"note,omitempty"`
}
