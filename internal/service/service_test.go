package service

import (
	"testing"
	"time"

	"theater-costume/internal/model"
	"theater-costume/internal/store"
)

func setupService() *Service {
	return NewService(store.NewMemoryStore())
}

func createTestShow(t *testing.T, svc *Service, name string, start, end time.Time) *model.Show {
	t.Helper()
	sh, err := svc.CreateShow(name, start, end, "测试剧场")
	if err != nil {
		t.Fatalf("CreateShow failed: %v", err)
	}
	return sh
}

func createTestCostume(t *testing.T, svc *Service, name, size, role, fabric, method string) *model.Costume {
	t.Helper()
	c, err := svc.CreateCostume(name, size, role, fabric, method)
	if err != nil {
		t.Fatalf("CreateCostume failed: %v", err)
	}
	return c
}

func TestNormalBusinessFlow(t *testing.T) {
	svc := setupService()
	sh := createTestShow(t, svc, "《哈姆雷特》第一场", time.Now().Add(24*time.Hour), time.Now().Add(25*time.Hour))
	c := createTestCostume(t, svc, "王子斗篷", "M", "王子", "丝绸", "干洗")

	// 1. 发放
	loan, err := svc.LoanCostume(c.ID, sh.ID)
	if err != nil {
		t.Fatalf("LoanCostume failed: %v", err)
	}
	gotC, _ := svc.GetCostume(c.ID)
	if gotC.Status != model.StatusInUse || gotC.CurrentLoanID != loan.ID {
		t.Fatalf("after loan, costume status = %s, want in_use", gotC.Status)
	}

	// 2. 归还，无污损
	_, err = svc.ReturnCostume(loan.ID, "")
	if err != nil {
		t.Fatalf("ReturnCostume failed: %v", err)
	}
	gotC, _ = svc.GetCostume(c.ID)
	if gotC.Status != model.StatusPendingWash || gotC.CurrentLoanID != "" {
		t.Fatalf("after return, costume status = %s, loanID = %s", gotC.Status, gotC.CurrentLoanID)
	}

	// 3. 创建批次并组批
	batch, err := svc.CreateWashBatch(c.Fabric, c.WashMethod)
	if err != nil {
		t.Fatalf("CreateWashBatch failed: %v", err)
	}
	if err := svc.AddCostumeToBatch(batch.ID, c.ID); err != nil {
		t.Fatalf("AddCostumeToBatch failed: %v", err)
	}
	gotC, _ = svc.GetCostume(c.ID)
	if gotC.Status != model.StatusWashing || gotC.CurrentBatchID != batch.ID {
		t.Fatalf("after add to batch, status = %s, batchID = %s", gotC.Status, gotC.CurrentBatchID)
	}

	// 4. 清洗
	if err := svc.ProcessBatchWashing(batch.ID); err != nil {
		t.Fatalf("ProcessBatchWashing failed: %v", err)
	}

	// 5. 复检合格
	if err := svc.InspectBatch(batch.ID, map[string]bool{c.ID: true}); err != nil {
		t.Fatalf("InspectBatch failed: %v", err)
	}
	gotC, _ = svc.GetCostume(c.ID)
	if gotC.Status != model.StatusAvailable || gotC.CurrentBatchID != "" {
		t.Fatalf("after inspect pass, status = %s, batchID = %s", gotC.Status, gotC.CurrentBatchID)
	}

	// 6. 查询可领用
	available, err := svc.QueryAvailableCostumes(sh.ID, c.Size, c.Role)
	if err != nil {
		t.Fatalf("QueryAvailableCostumes failed: %v", err)
	}
	if len(available) != 1 || available[0].ID != c.ID {
		t.Fatalf("available list = %+v, want costume %s", available, c.ID)
	}
}

func TestLoanFailsWithOpenDamage(t *testing.T) {
	svc := setupService()
	sh := createTestShow(t, svc, "测试场次", time.Now(), time.Now().Add(time.Hour))
	c := createTestCostume(t, svc, "服装A", "L", "角色A", "棉", "水洗")
	loan, _ := svc.LoanCostume(c.ID, sh.ID)
	_, err := svc.ReturnCostume(loan.ID, "袖口破损")
	if err != nil {
		t.Fatalf("ReturnCostume with damage failed: %v", err)
	}

	// 尝试再次发放，应失败且状态不变
	_, err = svc.LoanCostume(c.ID, sh.ID)
	if err != ErrOpenDamage {
		t.Fatalf("expected ErrOpenDamage, got %v", err)
	}
	gotC, _ := svc.GetCostume(c.ID)
	if gotC.Status != model.StatusPendingWash || gotC.ActiveDamageID == "" {
		t.Fatalf("status = %s, activeDamageID = %s, want pending_wash with open damage", gotC.Status, gotC.ActiveDamageID)
	}
}

func TestCostumeCannotBeInBatchAndLoan(t *testing.T) {
	svc := setupService()
	sh := createTestShow(t, svc, "冲突场次", time.Now(), time.Now().Add(time.Hour))
	c := createTestCostume(t, svc, "服装B", "S", "角色B", "羊毛", "干洗")
	loan, _ := svc.LoanCostume(c.ID, sh.ID)
	_, _ = svc.ReturnCostume(loan.ID, "")

	batch, _ := svc.CreateWashBatch(c.Fabric, c.WashMethod)
	if err := svc.AddCostumeToBatch(batch.ID, c.ID); err != nil {
		t.Fatalf("AddCostumeToBatch failed: %v", err)
	}

	// 尝试发放，应失败，因为状态为 washing
	_, err := svc.LoanCostume(c.ID, sh.ID)
	if err != ErrInvalidState {
		t.Fatalf("expected ErrInvalidState, got %v", err)
	}
	gotC, _ := svc.GetCostume(c.ID)
	if gotC.Status != model.StatusWashing {
		t.Fatalf("status = %s, want washing", gotC.Status)
	}
}

func TestRewashIsolationAndHistory(t *testing.T) {
	svc := setupService()
	sh := createTestShow(t, svc, "返洗测试场次", time.Now(), time.Now().Add(time.Hour))
	c := createTestCostume(t, svc, "服装C", "M", "角色C", "丝绸", "干洗")
	loan, _ := svc.LoanCostume(c.ID, sh.ID)
	_, _ = svc.ReturnCostume(loan.ID, "")

	batch, _ := svc.CreateWashBatch(c.Fabric, c.WashMethod)
	_ = svc.AddCostumeToBatch(batch.ID, c.ID)
	_ = svc.ProcessBatchWashing(batch.ID)

	// 第一次复检不合格
	if err := svc.InspectBatch(batch.ID, map[string]bool{c.ID: false}); err != nil {
		t.Fatalf("InspectBatch failed: %v", err)
	}
	gotC, _ := svc.GetCostume(c.ID)
	if gotC.Status != model.StatusRewash {
		t.Fatalf("after failed inspect, status = %s, want rewash", gotC.Status)
	}
	if gotC.CurrentBatchID != batch.ID {
		t.Fatalf("CurrentBatchID = %s, want %s", gotC.CurrentBatchID, batch.ID)
	}

	// 再次清洗并复检合格
	if err := svc.ProcessBatchWashing(batch.ID); err != nil {
		t.Fatalf("second ProcessBatchWashing failed: %v", err)
	}
	gotC, _ = svc.GetCostume(c.ID)
	if gotC.Status != model.StatusWashing {
		t.Fatalf("after rewash starts, status = %s, want washing", gotC.Status)
	}
	if err := svc.InspectBatch(batch.ID, map[string]bool{c.ID: true}); err != nil {
		t.Fatalf("second InspectBatch failed: %v", err)
	}
	gotC, _ = svc.GetCostume(c.ID)
	if gotC.Status != model.StatusAvailable || gotC.CurrentBatchID != "" {
		t.Fatalf("after pass, status = %s, batchID = %s", gotC.Status, gotC.CurrentBatchID)
	}

	// 检查历史记录：应包含两条轮次记录，第一条为 failed_rewash，第二条为 passed
	history, err := svc.GetCostumeWashHistory(c.ID)
	if err != nil {
		t.Fatalf("GetCostumeWashHistory failed: %v", err)
	}
	if len(history) != 2 {
		t.Fatalf("history len = %d, want 2", len(history))
	}
	if history[0].Status != model.ItemFailedRewash || history[1].Status != model.ItemPassed {
		t.Fatalf("history statuses = %s, %s; want failed_rewash, passed", history[0].Status, history[1].Status)
	}
}

func TestInspectRequiresCompleteKnownResultsAndKeepsState(t *testing.T) {
	svc := setupService()
	show := createTestShow(t, svc, "完整复检", time.Now(), time.Now().Add(time.Hour))
	c1 := createTestCostume(t, svc, "服装甲", "M", "角色", "棉", "水洗")
	c2 := createTestCostume(t, svc, "服装乙", "M", "角色", "棉", "水洗")
	for _, costume := range []*model.Costume{c1, c2} {
		loan, err := svc.LoanCostume(costume.ID, show.ID)
		if err != nil {
			t.Fatalf("LoanCostume failed: %v", err)
		}
		if _, err := svc.ReturnCostume(loan.ID, ""); err != nil {
			t.Fatalf("ReturnCostume failed: %v", err)
		}
	}
	batch, _ := svc.CreateWashBatch("棉", "水洗")
	_ = svc.AddCostumeToBatch(batch.ID, c1.ID)
	_ = svc.AddCostumeToBatch(batch.ID, c2.ID)
	_ = svc.ProcessBatchWashing(batch.ID)

	if err := svc.InspectBatch(batch.ID, map[string]bool{c1.ID: true}); err != ErrInvalidResult {
		t.Fatalf("missing result error = %v, want ErrInvalidResult", err)
	}
	if err := svc.InspectBatch(batch.ID, map[string]bool{c1.ID: true, c2.ID: true, "unknown": true}); err != ErrInvalidResult {
		t.Fatalf("unknown result error = %v, want ErrInvalidResult", err)
	}
	for _, costume := range []*model.Costume{c1, c2} {
		got, _ := svc.GetCostume(costume.ID)
		if got.Status != model.StatusWashing || got.CurrentBatchID != batch.ID {
			t.Fatalf("failed inspection changed costume %s: %+v", costume.ID, got)
		}
	}
	history, _ := svc.GetCostumeWashHistory(c1.ID)
	if len(history) != 1 || history[0].Status != model.ItemWashing {
		t.Fatalf("failed inspection changed history: %+v", history)
	}

	// 之前的失败复检不应破坏批次状态：补齐完整结果后仍能正常通过。
	if err := svc.InspectBatch(batch.ID, map[string]bool{c1.ID: true, c2.ID: true}); err != nil {
		t.Fatalf("complete inspect after failed attempts error = %v", err)
	}
	for _, costume := range []*model.Costume{c1, c2} {
		got, _ := svc.GetCostume(costume.ID)
		if got.Status != model.StatusAvailable || got.CurrentBatchID != "" {
			t.Fatalf("after complete inspect, costume %s = %+v, want available", costume.ID, got)
		}
	}
	history, _ = svc.GetCostumeWashHistory(c1.ID)
	if len(history) != 1 || history[0].Status != model.ItemPassed {
		t.Fatalf("after complete inspect, history = %+v, want single passed record", history)
	}
}

// TestInspectPartialFailureLeavesNoPartialUpdate 复现用户反馈：同一批次两件服装，
// 只提交一件复检结果时接口返回无效，但失败的那次复检绝不能让已填的那件提前合格，
// 也不能为不合格结果提前创建返洗轮次，否则后续补齐会撞上状态错误。
func TestInspectPartialFailureLeavesNoPartialUpdate(t *testing.T) {
	svc := setupService()
	show := createTestShow(t, svc, "部分更新回归", time.Now(), time.Now().Add(time.Hour))
	c1 := createTestCostume(t, svc, "服装甲", "M", "角色", "棉", "水洗")
	c2 := createTestCostume(t, svc, "服装乙", "M", "角色", "棉", "水洗")
	for _, costume := range []*model.Costume{c1, c2} {
		loan, _ := svc.LoanCostume(costume.ID, show.ID)
		_, _ = svc.ReturnCostume(loan.ID, "")
	}
	batch, _ := svc.CreateWashBatch("棉", "水洗")
	_ = svc.AddCostumeToBatch(batch.ID, c1.ID)
	_ = svc.AddCostumeToBatch(batch.ID, c2.ID)
	_ = svc.ProcessBatchWashing(batch.ID)

	// 只提交一件合格结果（漏填另一件）：必须整体失败，且 c1 不能提前合格。
	if err := svc.InspectBatch(batch.ID, map[string]bool{c1.ID: true}); err != ErrInvalidResult {
		t.Fatalf("partial pass error = %v, want ErrInvalidResult", err)
	}
	if got, _ := svc.GetCostume(c1.ID); got.Status != model.StatusWashing {
		t.Fatalf("partial pass leaked state: c1 status = %s, want washing", got.Status)
	}
	if history, _ := svc.GetCostumeWashHistory(c1.ID); len(history) != 1 || history[0].Status != model.ItemWashing {
		t.Fatalf("partial pass leaked history: %+v", history)
	}

	// 只提交一件不合格结果（漏填另一件）：必须整体失败，且不能提前创建返洗轮次。
	if err := svc.InspectBatch(batch.ID, map[string]bool{c2.ID: false}); err != ErrInvalidResult {
		t.Fatalf("partial fail error = %v, want ErrInvalidResult", err)
	}
	if got, _ := svc.GetCostume(c2.ID); got.Status != model.StatusWashing {
		t.Fatalf("partial fail leaked state: c2 status = %s, want washing", got.Status)
	}
	if history, _ := svc.GetCostumeWashHistory(c2.ID); len(history) != 1 || history[0].Status != model.ItemWashing {
		t.Fatalf("partial fail leaked history: %+v", history)
	}

	// 补齐完整结果后不应再遇到状态错误，批次能正常完成。
	if err := svc.InspectBatch(batch.ID, map[string]bool{c1.ID: true, c2.ID: true}); err != nil {
		t.Fatalf("complete inspect error = %v", err)
	}
	for _, costume := range []*model.Costume{c1, c2} {
		got, _ := svc.GetCostume(costume.ID)
		if got.Status != model.StatusAvailable || got.CurrentBatchID != "" {
			t.Fatalf("after complete inspect, costume %s = %+v, want available", costume.ID, got)
		}
	}
}

func TestMixedReinspectionAndCancelRestoreAllCostumes(t *testing.T) {
	svc := setupService()
	show := createTestShow(t, svc, "混合复检", time.Now(), time.Now().Add(time.Hour))
	c1 := createTestCostume(t, svc, "服装甲", "M", "角色", "棉", "水洗")
	c2 := createTestCostume(t, svc, "服装乙", "M", "角色", "棉", "水洗")
	for _, costume := range []*model.Costume{c1, c2} {
		loan, _ := svc.LoanCostume(costume.ID, show.ID)
		_, _ = svc.ReturnCostume(loan.ID, "")
	}
	batch, _ := svc.CreateWashBatch("棉", "水洗")
	_ = svc.AddCostumeToBatch(batch.ID, c1.ID)
	_ = svc.AddCostumeToBatch(batch.ID, c2.ID)
	_ = svc.ProcessBatchWashing(batch.ID)

	if err := svc.InspectBatch(batch.ID, map[string]bool{c1.ID: true, c2.ID: false}); err != nil {
		t.Fatalf("InspectBatch failed: %v", err)
	}
	passed, _ := svc.GetCostume(c1.ID)
	failed, _ := svc.GetCostume(c2.ID)
	if passed.Status != model.StatusWashing || passed.CurrentBatchID != batch.ID {
		t.Fatalf("passed costume escaped active batch: %+v", passed)
	}
	if failed.Status != model.StatusRewash || failed.CurrentBatchID != batch.ID {
		t.Fatalf("failed costume state = %+v", failed)
	}
	if err := svc.CancelBatch(batch.ID); err != nil {
		t.Fatalf("CancelBatch failed: %v", err)
	}
	for _, costume := range []*model.Costume{c1, c2} {
		got, _ := svc.GetCostume(costume.ID)
		if got.Status != model.StatusPendingWash || got.CurrentBatchID != "" {
			t.Fatalf("cancel did not restore costume %s: %+v", costume.ID, got)
		}
	}
}

func TestReinspectionRequiresAnotherWash(t *testing.T) {
	svc := setupService()
	show := createTestShow(t, svc, "返洗门禁", time.Now(), time.Now().Add(time.Hour))
	costume := createTestCostume(t, svc, "返洗服装", "M", "角色", "棉", "水洗")
	loan, _ := svc.LoanCostume(costume.ID, show.ID)
	_, _ = svc.ReturnCostume(loan.ID, "")
	batch, _ := svc.CreateWashBatch("棉", "水洗")
	_ = svc.AddCostumeToBatch(batch.ID, costume.ID)
	_ = svc.ProcessBatchWashing(batch.ID)
	_ = svc.InspectBatch(batch.ID, map[string]bool{costume.ID: false})

	if err := svc.InspectBatch(batch.ID, map[string]bool{costume.ID: true}); err != ErrInvalidState {
		t.Fatalf("inspection before rewash error = %v, want ErrInvalidState", err)
	}
	got, _ := svc.GetCostume(costume.ID)
	if got.Status != model.StatusRewash {
		t.Fatalf("failed reinspection changed status: %s", got.Status)
	}
}

func TestBatchMembershipFreezesWhenWashingStarts(t *testing.T) {
	svc := setupService()
	show := createTestShow(t, svc, "批次冻结", time.Now(), time.Now().Add(time.Hour))
	c1 := createTestCostume(t, svc, "服装甲", "M", "角色", "棉", "水洗")
	c2 := createTestCostume(t, svc, "服装乙", "M", "角色", "棉", "水洗")
	for _, costume := range []*model.Costume{c1, c2} {
		loan, _ := svc.LoanCostume(costume.ID, show.ID)
		_, _ = svc.ReturnCostume(loan.ID, "")
	}
	batch, _ := svc.CreateWashBatch("棉", "水洗")
	_ = svc.AddCostumeToBatch(batch.ID, c1.ID)
	_ = svc.ProcessBatchWashing(batch.ID)

	if err := svc.AddCostumeToBatch(batch.ID, c2.ID); err != ErrBatchNotActive {
		t.Fatalf("late AddCostumeToBatch error = %v, want ErrBatchNotActive", err)
	}
	got, _ := svc.GetCostume(c2.ID)
	if got.Status != model.StatusPendingWash || got.CurrentBatchID != "" {
		t.Fatalf("late add changed costume: %+v", got)
	}
}

func TestAvailableQueryUsesShowTimeSortsAndReturnsCopies(t *testing.T) {
	now := time.Date(2030, 1, 15, 12, 0, 0, 0, time.UTC)
	svc := NewServiceWithClock(store.NewMemoryStore(), func() time.Time { return now })
	ended := createTestShow(t, svc, "已结束场次", now.Add(-2*time.Hour), now.Add(-time.Hour))
	future := createTestShow(t, svc, "下一场", now.Add(time.Hour), now.Add(2*time.Hour))
	c1 := createTestCostume(t, svc, "服装甲", "M", "角色", "棉", "水洗")
	c2 := createTestCostume(t, svc, "服装乙", "M", "角色", "棉", "水洗")

	if _, err := svc.QueryAvailableCostumes(ended.ID, "M", "角色"); err != ErrShowEnded {
		t.Fatalf("ended show query error = %v, want ErrShowEnded", err)
	}
	available, err := svc.QueryAvailableCostumes(future.ID, "M", "角色")
	if err != nil {
		t.Fatalf("future query failed: %v", err)
	}
	if len(available) != 2 || available[0].ID != c1.ID || available[1].ID != c2.ID {
		t.Fatalf("available order = %+v", available)
	}
	available[0].Status = model.StatusInUse
	stored, _ := svc.GetCostume(c1.ID)
	if stored.Status != model.StatusAvailable {
		t.Fatalf("caller mutated stored costume through query result: %+v", stored)
	}
	stored.Name = "外部修改"
	again, _ := svc.GetCostume(c1.ID)
	if again.Name == "外部修改" {
		t.Fatal("GetCostume exposed mutable internal pointer")
	}
}

func TestCreateValidation(t *testing.T) {
	svc := setupService()
	if _, err := svc.CreateCostume("", "M", "角色", "棉", "水洗"); err != ErrInvalidInput {
		t.Fatalf("empty costume name error = %v", err)
	}
	now := time.Now()
	if _, err := svc.CreateShow("无效场次", now, now, "测试剧场"); err != ErrInvalidInput {
		t.Fatalf("invalid show window error = %v", err)
	}
}

func TestCancelBatchRestoresStatus(t *testing.T) {
	svc := setupService()
	sh := createTestShow(t, svc, "取消测试场次", time.Now(), time.Now().Add(time.Hour))
	c := createTestCostume(t, svc, "服装D", "XL", "角色D", "亚麻", "水洗")
	loan, _ := svc.LoanCostume(c.ID, sh.ID)
	_, _ = svc.ReturnCostume(loan.ID, "")

	batch, _ := svc.CreateWashBatch(c.Fabric, c.WashMethod)
	_ = svc.AddCostumeToBatch(batch.ID, c.ID)
	_ = svc.ProcessBatchWashing(batch.ID)

	if err := svc.CancelBatch(batch.ID); err != nil {
		t.Fatalf("CancelBatch failed: %v", err)
	}
	gotC, _ := svc.GetCostume(c.ID)
	if gotC.Status != model.StatusPendingWash {
		t.Fatalf("after cancel, status = %s, want pending_wash", gotC.Status)
	}
	if gotC.CurrentBatchID != "" {
		t.Fatalf("CurrentBatchID = %s, want empty", gotC.CurrentBatchID)
	}
}

func TestQueryAvailableCostumesFilter(t *testing.T) {
	svc := setupService()
	sh := createTestShow(t, svc, "查询场次", time.Now().Add(48*time.Hour), time.Now().Add(50*time.Hour))

	// 创建多件服装
	c1 := createTestCostume(t, svc, "服装1", "M", "王子", "丝绸", "干洗")
	c2 := createTestCostume(t, svc, "服装2", "L", "国王", "丝绸", "干洗")
	c3 := createTestCostume(t, svc, "服装3", "M", "王子", "棉", "水洗")
	c4 := createTestCostume(t, svc, "服装4", "M", "王子", "丝绸", "干洗")

	// c4 设为不可用（例如已领出）
	loan, _ := svc.LoanCostume(c4.ID, sh.ID)
	_ = loan // 保持未归还

	// c3 有未关闭污损？或者直接状态不是 available，这里不做，因为 c3 是 available 但 fabric 不匹配可能不影响查询，但查询条件没有 fabric，所以 c3 会返回
	// 但我们希望过滤掉 size/role 不匹配的

	// 查询 M 尺码、王子角色
	available, err := svc.QueryAvailableCostumes(sh.ID, "M", "王子")
	if err != nil {
		t.Fatalf("QueryAvailableCostumes failed: %v", err)
	}
	// 应该包含 c1 和 c3? c3 面料水洗但查询不涉及面料，所以应包含。但 c3 状态 available
	// c4 已领出，状态 in_use，不应包含
	// c2 角色/尺码不匹配
	expectedIDs := map[string]bool{c1.ID: true, c3.ID: true}
	if len(available) != 2 {
		t.Fatalf("available len = %d, want 2; list: %+v", len(available), available)
	}
	for _, c := range available {
		if !expectedIDs[c.ID] {
			t.Fatalf("unexpected costume %s in result", c.ID)
		}
	}

	// 查询角色国王
	availableKing, err := svc.QueryAvailableCostumes(sh.ID, "", "国王")
	if err != nil {
		t.Fatalf("QueryAvailableCostumes king failed: %v", err)
	}
	if len(availableKing) != 1 || availableKing[0].ID != c2.ID {
		t.Fatalf("king available = %+v, want only c2", availableKing)
	}
}
