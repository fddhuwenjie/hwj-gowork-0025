# HTTP API 约定

服务默认监听 `:8080`，所有请求和响应均使用 JSON。业务校验失败返回 `400`，资源不存在返回 `404`，方法不支持返回 `405`。

## 服装和场次

- `POST /costumes`：创建服装，`name`、`size`、`role`、`fabric` 和 `wash_method` 均为必填项。
- `GET /costumes/{id}`：查询服装当前状态，返回值是状态快照，调用方不能通过修改响应影响服务内数据。
- `POST /shows`：创建演出场次，结束时间必须晚于开始时间。
- `GET /costumes/available?show_id={id}&size={size}&role={role}`：查询指定未结束场次可领用的服装，并按服装编号稳定排序。

## 领用、归还和污损

- `POST /loans`：为指定场次领用一件当前可用、没有活动批次且不存在未关闭污损的服装。
- `POST /returns`：归还活动领用记录，服装进入待洗护状态；提供 `damage_description` 时同步创建未关闭污损记录。
- `POST /damages/{id}/close`：关闭污损记录，重复关闭返回错误。

## 洗护批次

- `POST /wash-batches`：按面料和洗护方式创建空批次。
- `POST /wash-batches/{id}/costumes`：在清洗开始前加入待洗护服装；开始清洗后批次成员冻结。
- `POST /wash-batches/{id}/wash`：将当前轮次所有待清洗项推进为清洗中；空批次或没有待清洗项时失败。
- `POST /wash-batches/{id}/inspect`：一次提交当前轮次全部待检项，`results` 的键必须与待检服装编号完全一致。
- `POST /wash-batches/{id}/cancel`：取消未结束批次，并原子恢复批次内全部服装加入前的状态。

复检失败会保留原轮次并创建新的返洗轮次。返洗轮次必须再次执行清洗后才可复检。只要批次中仍有返洗项，已通过服装也不会提前释放；整批通过后才统一恢复为可领用状态。

## 历史查询

- `GET /costumes/{id}/wash-history`：返回服装在各洗护批次中的轮次历史，记录包含 `batch_id`、轮次、结果和备注，并按批次编号及轮次稳定排序。
