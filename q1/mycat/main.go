package main

import (
	"os"
	"syscall"
)

func main(){

	// 1. 引数チェック: os.Args[1] がファイル名。なければ標準エラー(fd 2)に使い方を書いて終了
	if len(os.Args) < 2 {
		syscall.Write(2, []byte("ファイルパスを1つ以上入力してください。\n"))
		os.Exit(1)
	}
	path := os.Args[1]

	// 2. fd, err := syscall.Open(...) でファイルを開く
	fd, err := syscall.Open(path, syscall.O_RDONLY, 0)

	// 3. err が nil でなければ、標準エラーにメッセージを書いて終了
	if err != nil {
		syscall.Write(2, []byte("予期せぬエラーが発生しました。\n"))
		println("エラーの時のfdの中身:", fd)
		os.Exit(1)
	}

	buf := make([]byte, 4096)

	for {
		n, err := syscall.Read(fd, buf)

		if err != nil {
			syscall.Write(2, []byte("ファイルの中身の読み込みに失敗しました。\n"))
			syscall.Close(fd)
			os.Exit(1)
		}

		if n == 0 {
			break
		}

		m, err := syscall.Write(1, buf[:n])

		if err != nil {
			syscall.Write(2, []byte("書き込みに失敗しました。\n"))
			syscall.Close(fd)
			os.Exit(1)
		}

		for m < n {
			writed, err := syscall.Write(1, buf[m:n])

			if err != nil {
				syscall.Write(2, []byte("残りの書き込みに失敗しました。\n"))
				syscall.Close(fd)
				os.Exit(1)
			}
			m += writed
		}
	}
	// 4. syscall.Close(fd)
	syscall.Close(fd)

}