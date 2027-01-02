//go:build windows

package platform

import (
	"fmt"
	"os"
	"testing"
)

func TestTryAcquireSingleInstance(t *testing.T) {
	name := fmt.Sprintf("Local\\Wordling.Test.%d", os.Getpid())
	acquired, err := TryAcquireSingleInstance(name)
	if err != nil || !acquired {
		t.Fatalf("首次获取单实例互斥锁失败: acquired=%v err=%v", acquired, err)
	}
	defer ReleaseSingleInstance()

	acquired, err = TryAcquireSingleInstance(name)
	if err != nil {
		t.Fatalf("第二次获取单实例互斥锁返回错误: %v", err)
	}
	if acquired {
		t.Fatal("已有实例时再次获取应返回 false")
	}

	ReleaseSingleInstance()
	acquired, err = TryAcquireSingleInstance(name)
	if err != nil || !acquired {
		t.Fatalf("释放后应能重新获取单实例互斥锁: acquired=%v err=%v", acquired, err)
	}
	ReleaseSingleInstance()
}
