package main

import "os"

func writeFileForTest(path, content string) error {
	return os.WriteFile(path, []byte(content), 0o644)
}
