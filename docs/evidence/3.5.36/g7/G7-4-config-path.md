# G7-4 配置路径回读（R0.8 §14.1 第 4 项）

日期: 2026-12-21；staging: `/opt/data/cache/scratch/ml-3.5.36/g7c`，端口 `127.0.0.1:18081`
方法: 在 staging DB 副本（subset 模板）上设置临时管理员口令（bcrypt，Go 临时程序生成，口令不入证据），登录 → `GET /api/config` 回读 → `PUT /api/config` 写 `parallel.seamless_switch: true` → 回读 → 重启实例 → 再回读；另以无 `seamless_switch` 键的配置（nokey.yaml）验证默认 false。
执行: `scratch/g7c_run_d.py`；记录: `g7c/phaseD.json`

## 结果

| 步骤 | 结果 |
|---|---|
| 默认（nokey.yaml 无该键）回读 | `false` ✓（默认 false） |
| PUT `parallel.seamless_switch: true` | HTTP 200 `{"applied":["parallel.seamless_switch"],"ok":true}` ✓ |
| PUT 后回读 | `true` ✓ |
| 配置文件落盘 | `seamless_switch: true` 写入 nokey.yaml（sha 前后变化，has_key=true）✓ |
| 重启后回读 | `true` ✓（保存后重启生效） |
| 登录 | 200 ✓（staging 副本临时口令，bcrypt 校验通过） |

**G7-4 判定: PASS**

备注：
- 首次脚本判定条件用 `is False` 比较字符串导致误判 FAIL，行为本身全部正确，已修正判定并保留原始 phaseD.json 修正记录。
- 未写键默认 false 另由具名测试 `TestSeamlessSwitchConfigLoad`（internal/config）与 `TestMainWiresSeamlessSwitch`（main_wiring_r4_test.go）覆盖，r08-clean2 switch-config.log PASS。
- 生产认证/生产配置未做任何修改；临时口令与 hash 仅存于 staging 副本与脚本内存，不进入证据。
