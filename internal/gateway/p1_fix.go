package gateway

import "io"

// checkedWrite 把短写（n < len(b) 且 err == nil）统一转为 io.ErrShortWrite。
// writeChunk 的 sent 只在完整成功写入后推进；短写必须按失败处理，
// 否则 rec.have == sent 的安全边界会变成“客户端实际少收”的伪边界。
func checkedWrite(w io.Writer, b []byte) (int, error) {
	n, err := w.Write(b)
	if err == nil && n != len(b) {
		err = io.ErrShortWrite
	}
	return n, err
}
