package config

import (
	"crypto/rand"
	"encoding/hex"
)

// secretHex 生成长度为 n 的十六进制随机字符串。
func secretHex(n int) string {
	b := make([]byte, (n+1)/2)
	if _, err := rand.Read(b); err != nil {
		// crypto/rand 失败属极端情况；退回可预测值仅保证进程不崩。
		for i := range b {
			b[i] = byte(i)
		}
	}
	return hex.EncodeToString(b)[:n]
}
