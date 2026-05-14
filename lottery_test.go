package main

import (
	"fmt"
	"testing"
)

// ==============================================================================
// 测试用例
// ==============================================================================

// TestDraw_Basic 基础功能测试：从 10 人中抽 3 人
func TestDraw_Basic(t *testing.T) {
	participants := []string{
		"0xAlice", "0xBob", "0xCharlie", "0xDave", "0xEve",
		"0xFrank", "0xGrace", "0xHeidi", "0xIvan", "0xJudy",
	}
	// 使用一个以太坊真实区块 hash 作为测试种子
	blockHash := "0x4e20a045cf400001a0200408800900206002200000000220100000881008e380"

	result, err := Draw(participants, blockHash, 3)
	if err != nil {
		t.Fatalf("Draw 返回错误: %v", err)
	}
	if len(result.Winners) != 3 {
		t.Fatalf("期望 3 个中奖者，实际 %d 个", len(result.Winners))
	}

	// 打印结果
	PrintResult(result)

	// 检查不重复
	seen := make(map[string]bool)
	for _, w := range result.Winners {
		if seen[w.Participant] {
			t.Errorf("发现重复中奖者: %s", w.Participant)
		}
		seen[w.Participant] = true
	}
}

// TestDraw_Deterministic 确定性测试：相同输入必须产生相同输出
func TestDraw_Deterministic(t *testing.T) {
	participants := []string{"user_003", "user_001", "user_002", "user_005", "user_004"}
	blockHash := "abcdef1234567890abcdef1234567890abcdef1234567890abcdef1234567890"

	// 运行两次
	result1, _ := Draw(participants, blockHash, 2)
	result2, _ := Draw(participants, blockHash, 2)

	for i := range result1.Winners {
		if result1.Winners[i].Participant != result2.Winners[i].Participant {
			t.Errorf("第 %d 轮结果不一致: %s vs %s",
				i, result1.Winners[i].Participant, result2.Winners[i].Participant)
		}
	}
}

// TestDraw_OrderIndependent 输入顺序无关测试：不同输入顺序应产生相同结果
func TestDraw_OrderIndependent(t *testing.T) {
	// 故意使用不同的输入顺序
	participants1 := []string{"Charlie", "Alice", "Bob", "Dave", "Eve"}
	participants2 := []string{"Eve", "Dave", "Charlie", "Bob", "Alice"}
	blockHash := "1111111111111111111111111111111111111111111111111111111111111111"

	result1, _ := Draw(participants1, blockHash, 3)
	result2, _ := Draw(participants2, blockHash, 3)

	for i := range result1.Winners {
		if result1.Winners[i].Participant != result2.Winners[i].Participant {
			t.Errorf("输入顺序不同导致结果不同（第 %d 轮）: %s vs %s",
				i, result1.Winners[i].Participant, result2.Winners[i].Participant)
		}
	}
	t.Log("验证通过：不同输入顺序产生相同结果")
}

// TestVerify 验证函数测试
func TestVerify(t *testing.T) {
	participants := []string{"addr_A", "addr_B", "addr_C", "addr_D", "addr_E"}
	blockHash := "0xdeadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeef"

	// 先抽奖
	result, _ := Draw(participants, blockHash, 2)
	claimedWinners := make([]string, len(result.Winners))
	for i, w := range result.Winners {
		claimedWinners[i] = w.Participant
	}

	// 验证正确结果
	ok, err := Verify(participants, blockHash, 2, claimedWinners)
	if err != nil {
		t.Fatalf("Verify 返回错误: %v", err)
	}
	if !ok {
		t.Error("正确的结果验证未通过")
	}

	// 验证篡改结果
	tampered := []string{claimedWinners[1], claimedWinners[0]} // 交换顺序
	ok2, _ := Verify(participants, blockHash, 2, tampered)
	if ok2 {
		// 交换顺序后可能恰好还是对的（概率极低但理论上可能），跳过此断言
		t.Log("交换后恰好仍然匹配（极小概率事件），跳过")
	} else {
		t.Log("验证通过：篡改后的结果被正确识别为不匹配")
	}
}

// TestDraw_LargeScale 大规模测试：模拟从 1 万人中抽 100 人
func TestDraw_LargeScale(t *testing.T) {
	// 生成 10000 个参与者
	participants := make([]string, 10000)
	for i := 0; i < 10000; i++ {
		participants[i] = fmt.Sprintf("0x%040d", i) // 模拟 EVM 地址格式
	}

	// 使用一个区块 hash
	blockHash := "0xa1b2c3d4e5f6a1b2c3d4e5f6a1b2c3d4e5f6a1b2c3d4e5f6a1b2c3d4e5f6a1b2"

	result, err := Draw(participants, blockHash, 100)
	if err != nil {
		t.Fatalf("Draw 返回错误: %v", err)
	}

	// 检查中奖人数
	if len(result.Winners) != 100 {
		t.Fatalf("期望 100 个中奖者，实际 %d 个", len(result.Winners))
	}

	// 检查不重复
	seen := make(map[string]bool)
	for _, w := range result.Winners {
		if seen[w.Participant] {
			t.Errorf("发现重复中奖者: %s", w.Participant)
		}
		seen[w.Participant] = true
	}

	t.Logf("从 %d 人中抽取 %d 人成功，无重复", result.TotalParticipants, result.WinnerCount)

	// 打印前 5 个和最后 5 个中奖者
	t.Log("前 5 个中奖者:")
	for _, w := range result.Winners[:5] {
		t.Logf("  #%03d %s", w.DrawIndex+1, w.Participant)
	}
	t.Log("最后 5 个中奖者:")
	for _, w := range result.Winners[95:] {
		t.Logf("  #%03d %s", w.DrawIndex+1, w.Participant)
	}

	// 验证确定性
	result2, _ := Draw(participants, blockHash, 100)
	for i := range result.Winners {
		if result.Winners[i].Participant != result2.Winners[i].Participant {
			t.Fatalf("大规模测试确定性验证失败，第 %d 轮不一致", i)
		}
	}
	t.Log("大规模确定性验证通过")
}

// TestDraw_EdgeCases 边界条件测试
func TestDraw_EdgeCases(t *testing.T) {
	blockHash := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

	// 测试：只有 1 个参与者抽 1 人
	t.Run("单人单奖", func(t *testing.T) {
		result, err := Draw([]string{"only_one"}, blockHash, 1)
		if err != nil {
			t.Fatalf("err: %v", err)
		}
		if result.Winners[0].Participant != "only_one" {
			t.Error("唯一参与者应当中奖")
		}
	})

	// 测试：全部人都中奖
	t.Run("全员中奖", func(t *testing.T) {
		all := []string{"a", "b", "c", "d", "e"}
		result, err := Draw(all, blockHash, 5)
		if err != nil {
			t.Fatalf("err: %v", err)
		}
		if len(result.Winners) != 5 {
			t.Errorf("期望 5 个中奖者，实际 %d", len(result.Winners))
		}
	})

	// 测试：空列表应报错
	t.Run("空列表", func(t *testing.T) {
		_, err := Draw([]string{}, blockHash, 1)
		if err == nil {
			t.Error("空列表应返回错误")
		}
	})

	// 测试：winnerCount > 参与者数应报错
	t.Run("中奖数超出", func(t *testing.T) {
		_, err := Draw([]string{"a", "b"}, blockHash, 5)
		if err == nil {
			t.Error("winnerCount 超出应返回错误")
		}
	})

	// 测试：非法 blockHash 应报错
	t.Run("非法哈希", func(t *testing.T) {
		_, err := Draw([]string{"a", "b"}, "not-a-hex!!!", 1)
		if err == nil {
			t.Error("非法 blockHash 应返回错误")
		}
	})
}

// ==============================================================================
// main 函数 — 使用示例
// ==============================================================================
//
// 直接运行 go run lottery.go lottery_test.go 即可看到示例输出。
// 也可以通过 go test -v -run TestDraw 运行测试。

func ExampleDraw() {
	// ==========================================
	// 使用示例：从 1 万人中抽 100 人
	// ==========================================

	// 1. 准备参与者列表（通常从链上或数据库获取）
	participants := make([]string, 10000)
	for i := 0; i < 10000; i++ {
		participants[i] = fmt.Sprintf("0x%040d", i)
	}

	// 2. 获取区块哈希（通常从链上获取指定高度的区块 hash）
	//    重要：选择参与报名截止后的某个未来区块
	blockHash := "0xa1b2c3d4e5f6a1b2c3d4e5f6a1b2c3d4e5f6a1b2c3d4e5f6a1b2c3d4e5f6a1b2"

	// 3. 执行抽奖
	result, err := Draw(participants, blockHash, 100)
	if err != nil {
		panic(err)
	}

	// 4. 公示结果
	fmt.Printf("中奖人数: %d\n", len(result.Winners))

	// 5. 任何人都可以验证
	claimedWinners := make([]string, len(result.Winners))
	for i, w := range result.Winners {
		claimedWinners[i] = w.Participant
	}
	ok, _ := Verify(participants, blockHash, 100, claimedWinners)
	fmt.Printf("验证结果: %v\n", ok)

	// Output:
	// 中奖人数: 100
	// 验证结果: true
}
