# Realm CRUD 窄批第二轮补修

## 原独立复审结论（保留，不改判）

批次 deleg_aad8720c，Reviewer sa-0-4c0290e6，只读未执行测试。

原结论为暂缓提交：DELETE 使用 URL.Query() 忽略查询解析错误，非法 expected_policy_gen 被丢弃后回退到未提供代次的无条件删除。复审还指出 trigger失败断言不精确、成功CAS未断言行消失、冲突未比较全部副作用；PUT Host冲突、PUT/PATCH负代次、Node错误状态码、PUT提交后重读代次属于既有全CRUD遗留，不是该窄批引入，不能据此关闭原始finding。

## 补修与实测

- 先红复现 `%ZZ` 与 `1;bad`：两个独立fixture均误返回200且六表状态变化，真实退出1。
- 改为入口 url.ParseQuery，任何查询解析错误返回400；后续DELETE仅从解析成功的query读取CAS参数。
- trigger故障断言改为精确400且包含注入错误；匹配CAS成功后确认策略不存在；过期CAS同时确认六表快照不变。
- 本轮具名组 EXIT=0；store整包race EXIT=0；API整包 EXIT=0。均为未提交工作树诊断，不是最终HEAD或正式G4。
- 补修后已恢复同一Reviewer复检，批次 deleg_44b38be2；结果尚待返回，不自行把原阻断改为PASS。
- 未改Schema/配置/部署，未提交推送。RELEASE_READY=false。

## 原始日志 SHA-256

- `r29-query-red.log` `efaca874b87cf25b42e004569a4cf3dc2de8cbf1a4c0b4406e511853f32aedfa`
- `r29-crud-r2-green.log` `7b93224aa55e4419d6199baf798aba396d3e2932636717b1624e674ed3189d8b`
- `r29-crud-r2-store-race.log` `bc83d53acc24abdac7fc2e6a74383014ce59199ee0dd1b969352193997288c88`
- `r29-crud-r2-api.log` `04f3ae8c61d7d7693e507cc7be62e6901c6071735a4b6b16ed931f19bff1c8d8`
