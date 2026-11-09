package tongji

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"fmt"
	"strings"
)

// Encrypt 接收会话原始 aesKey、aesIv，返回尚未 URL 编码的 Base64 密文。
func Encrypt(value, aesKey, aesIV string) (string, error) {
	return encrypt(value, swapAdjacent(aesKey), swapAdjacent(aesIV))
}

// StaticEncrypt 使用前端 staticEncrypt 的常量，仅用于复现已保存的样本。
func StaticEncrypt(value string) (string, error) {
	return encrypt(value, "fCm^7p1AwqKPTNjn", "MaW5a2v%%I9em$UI")
}

func encrypt(value, key, iv string) (string, error) {
	block, err := aes.NewCipher([]byte(key))
	if err != nil {
		return "", err
	}

	plaintext := []byte(encodeURIComponent(value))
	padding := aes.BlockSize - len(plaintext)%aes.BlockSize
	plaintext = append(plaintext, bytes.Repeat([]byte{byte(padding)}, padding)...)

	ciphertext := make([]byte, len(plaintext))
	cipher.NewCBCEncrypter(block, []byte(iv)).CryptBlocks(ciphertext, plaintext)

	return base64.StdEncoding.EncodeToString(ciphertext), nil
}

func swapAdjacent(value string) string {
	chars := []rune(value)
	for i := 0; i+1 < len(chars); i += 2 {
		chars[i], chars[i+1] = chars[i+1], chars[i]
	}

	return string(chars)
}

// 与 JavaScript encodeURIComponent 一致，保留 !'()*，空格编码为 %20。
func encodeURIComponent(value string) string {
	var encoded strings.Builder

	for _, b := range []byte(value) {
		if b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || strings.ContainsRune("-_.!~*'()", rune(b)) {
			encoded.WriteByte(b)
		} else {
			fmt.Fprintf(&encoded, "%%%02X", b)
		}
	}

	return encoded.String()
}
