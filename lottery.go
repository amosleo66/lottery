// ==============================================================================
// 可验证公平抽奖算法 (Provably Fair Lottery)
// ==============================================================================
//
// 【原理概述】
//
// 本算法利用区块链上某个区块的 Hash 作为唯一随机源，从 N 个参与者中公平地
// 选出 K 个中奖者。整个过程是确定性的——任何人只要拥有相同的输入（参与者列表
// + 区块Hash），就能复现完全一致的结果，从而实现"可验证公平"。
//
// 【为什么公平？】
//
// 1. 区块 Hash 不可预知：抽奖使用的区块高度在参与截止后才产生，平台和参与者
//    都无法提前得知该区块的 Hash 值。
// 2. 区块 Hash 不可篡改：区块一旦被确认，其 Hash 就被整个区块链网络共识锁定，
//    任何人（包括矿工）都无法修改。
// 3. 算法确定性：SHA-256 是确定性函数，相同输入永远产生相同输出。
//    没有任何"服务端密钥"或"后门"，完全去信任化 (trustless)。
// 4. 排序确定性：参与者列表按字典序排序，消除了"谁排前面谁有利"的争议。
//
// 【算法步骤】
//
// 输入：
//   - participants []string : 所有参与者的唯一标识列表（如钱包地址、用户ID等）
//   - blockHash    string   : 指定区块高度的 Hash（十六进制字符串，如 "0xabc123..."）
//   - winnerCount  int      : 需要抽取的中奖人数
//
// 步骤：
//   1. 将参与者列表按字典序（lexicographic order）升序排序，得到确定的顺序。
//   2. 初始化候选池 = 排序后的完整列表，大小 = N。
//   3. 循环 K 次（K = winnerCount），每次抽取一个中奖者：
//      a. 计算本轮种子：seed_i = SHA-256(blockHash + "/" + i)
//         - blockHash 是全局随机源
//         - "/" 是分隔符，防止拼接歧义
//         - i 是轮次编号（0, 1, 2, ...），确保每轮种子不同
//      b. 将 seed_i（32 字节）的前 8 字节解释为 uint64 大端序整数
//      c. 计算索引：index = uint64_value % 当前候选池大小
//      d. 从候选池中取出 index 位置的参与者，加入中奖列表
//      e. 将该参与者从候选池中移除（不放回抽样）
//   4. 返回中奖者列表。
//
// 【为什么用 SHA-256(blockHash + "/" + i) 而不是直接切割 blockHash？】
//
// 一个区块 Hash 只有 32 字节（256 bit），最多提供约 8 个 uint32 随机数。
// 但我们需要 100 个随机数（抽 100 人），所以必须用"派生"的方式从一个种子
// 扩展出任意多个独立的随机数。SHA-256(seed + counter) 是密码学中标准的
// PRF（伪随机函数）用法，每个 counter 值产生的输出与其他值统计独立。
//
// 【不放回抽样 (Sampling Without Replacement)】
//
// 这和现实中"从箱子里摸球"是一样的：摸出一个球后不放回，下次从剩余的球里摸。
// 具体实现是每次用 index = random % len(remaining) 从候选池中选一个，
// 然后把它移除。这保证了：
//   - 同一个人不会被重复抽中
//   - 每个人被抽中的概率始终是 1/剩余人数（均匀分布）
//
// 【可验证性】
//
// 任何人拿到以下三个公开信息，就能独立验证抽奖结果：
//   1. 参与者列表（可从链上/后端查询）
//   2. 区块 Hash（可从区块链浏览器查询）
//   3. 本算法源码（开源）
// 运行算法，对比输出是否与公布的中奖名单一致即可。
//
// ==============================================================================

package main

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
)

// ==============================================================================
// 核心数据结构
// ==============================================================================

// LotteryResult 抽奖结果
//
// 包含完整的抽奖输入参数和输出结果，便于事后验证。
// 验证者只需要 BlockHash + Participants 即可重新运行算法验证 Winners。
type LotteryResult struct {
	// BlockHash 使用的区块哈希（去掉 0x 前缀的纯十六进制字符串）
	BlockHash string `json:"block_hash"`

	// TotalParticipants 参与者总数
	TotalParticipants int `json:"total_participants"`

	// WinnerCount 中奖人数
	WinnerCount int `json:"winner_count"`

	// Winners 中奖者列表，按抽取顺序排列
	// Winners[0] 是第一个被抽中的，Winners[1] 是第二个，依此类推
	Winners []LotteryWinner `json:"winners"`
}

// LotteryWinner 单个中奖者信息
type LotteryWinner struct {
	// DrawIndex 抽取轮次（从 0 开始）
	// 即：这个人是第几个被抽中的
	DrawIndex int `json:"draw_index"`

	// Participant 参与者标识（原始输入值）
	Participant string `json:"participant"`

	// OriginalIndex 该参与者在排序后列表中的原始索引位置
	// 用于验证时追溯
	OriginalIndex int `json:"original_index"`

	// RoundSeedHex 本轮使用的种子哈希（十六进制）
	// 即 SHA-256(blockHash + "/" + drawIndex) 的结果
	// 公开此值便于逐轮验证
	RoundSeedHex string `json:"round_seed_hex"`
}

// ==============================================================================
// 核心抽奖函数
// ==============================================================================

// Draw 执行可验证公平抽奖
//
// 从 participants 中随机选出 winnerCount 个中奖者。
// 随机源为 blockHash（区块链上某个区块的哈希值）。
//
// 参数说明：
//
//   - participants []string :
//     所有参与者的唯一标识列表。可以是钱包地址、用户ID、手机号等任意字符串。
//     注意：函数内部会对列表进行字典序排序，调用者无需预先排序。
//     注意：去重由上游调用方负责，本函数不做重复检查。如果列表中有重复项，
//     重复的参与者会获得多次中奖机会（相当于多张彩票）。
//
//   - blockHash string :
//     区块哈希值，十六进制字符串。支持带 "0x" 前缀或不带。
//     例如："0x4e20...abc" 或 "4e20...abc"
//     这是整个抽奖的唯一随机源。
//     建议：使用参与报名截止后的某个未来区块高度的 Hash。
//
//   - winnerCount int :
//     需要抽取的中奖人数。必须满足 0 < winnerCount <= len(participants)。
//
// 返回值：
//
//   - *LotteryResult : 抽奖结果，包含输入参数摘要和中奖者详情
//   - error          : 参数校验失败时返回错误
//
// 使用示例：
//
//	participants := []string{"0xAlice", "0xBob", "0xCharlie", ...} // 1万个地址
//	blockHash := "0x4e20..."  // 某个区块的 hash
//	result, err := Draw(participants, blockHash, 100)
//	// result.Winners 即为 100 个中奖者
func Draw(participants []string, blockHash string, winnerCount int) (*LotteryResult, error) {
	// ========================================
	// 第一步：参数校验
	// ========================================

	if len(participants) == 0 {
		return nil, fmt.Errorf("participants must not be empty")
	}
	if winnerCount <= 0 {
		return nil, fmt.Errorf("winnerCount must be greater than 0, got: %d", winnerCount)
	}
	if winnerCount > len(participants) {
		return nil, fmt.Errorf("winnerCount(%d) must not exceed total participants(%d)", winnerCount, len(participants))
	}
	if blockHash == "" {
		return nil, fmt.Errorf("blockHash must not be empty")
	}

	// ========================================
	// 第二步：标准化 blockHash
	// ========================================
	// 去掉 "0x" 前缀，统一为纯十六进制小写字符串
	// 这样无论传入 "0xABC" 还是 "abc" 都能得到一致结果
	normalizedHash := strings.ToLower(strings.TrimPrefix(blockHash, "0x"))

	// 校验是否为合法十六进制
	if _, err := hex.DecodeString(normalizedHash); err != nil {
		return nil, fmt.Errorf("blockHash is not a valid hex string: %w", err)
	}

	// ========================================
	// 第三步：参与者排序
	// ========================================
	// 复制一份，避免修改调用者的切片
	sorted := make([]string, len(participants))
	copy(sorted, participants)

	// 按字典序升序排序（确保顺序确定性）
	// 无论调用者传入什么顺序，排序后结果一致
	// 注意：去重由上游调用方负责，本函数不做重复检查
	sort.Strings(sorted)

	// ========================================
	// 第四步：构建候选池（带原始索引）
	// ========================================
	type candidate struct {
		participant   string // 参与者标识
		originalIndex int    // 在排序后列表中的索引
	}

	pool := make([]candidate, len(sorted))
	for i, p := range sorted {
		pool[i] = candidate{participant: p, originalIndex: i}
	}

	// ========================================
	// 第五步：逐轮抽取（核心算法）
	// ========================================
	winners := make([]LotteryWinner, 0, winnerCount)

	for i := 0; i < winnerCount; i++ {
		// ---------------------------------------------------
		// 5a. 计算本轮种子
		// ---------------------------------------------------
		// seed_i = SHA-256(normalizedHash + "/" + i)
		//
		// 为什么要加 "/" 分隔符？
		//   防止拼接歧义。例如 hash="abc" + i=12 和 hash="abc1" + i=2
		//   不加分隔符都是 "abc12"，加了分隔符分别是 "abc/12" 和 "abc1/2"。
		//
		// 为什么用 SHA-256 而不是直接切片？
		//   一个 hash 只有 32 字节，不够 100 轮使用。
		//   SHA-256(seed + counter) 是标准的 PRF 派生方式。
		roundInput := fmt.Sprintf("%s/%d", normalizedHash, i)
		roundSeed := sha256.Sum256([]byte(roundInput))

		// ---------------------------------------------------
		// 5b. 将种子前 8 字节转为 uint64
		// ---------------------------------------------------
		// 为什么取前 8 字节？
		//   uint64 有 2^64 ≈ 1.8×10^19 种可能，对于 10000 人的候选池
		//   来说精度远超所需，取模偏差 (modulo bias) 可忽略不计。
		//   (偏差 ≈ 10000 / 2^64 ≈ 5.4×10^-16，完全可以忽略)
		//
		// 使用大端序 (BigEndian) 是为了与大多数区块链的字节序约定一致。
		randomUint64 := binary.BigEndian.Uint64(roundSeed[:8])

		// ---------------------------------------------------
		// 5c. 映射到候选池索引
		// ---------------------------------------------------
		// index = randomUint64 % 当前候选池大小
		//
		// 候选池大小从 N 递减到 N-K+1：
		//   第 0 轮: pool 大小 = 10000，index ∈ [0, 9999]
		//   第 1 轮: pool 大小 = 9999， index ∈ [0, 9998]
		//   ...
		//   第 99 轮: pool 大小 = 9901，index ∈ [0, 9900]
		poolSize := uint64(len(pool))
		index := randomUint64 % poolSize

		// ---------------------------------------------------
		// 5d. 取出中奖者并从候选池移除（不放回抽样）
		// ---------------------------------------------------
		winner := pool[index]

		winners = append(winners, LotteryWinner{
			DrawIndex:     i,
			Participant:   winner.participant,
			OriginalIndex: winner.originalIndex,
			RoundSeedHex:  hex.EncodeToString(roundSeed[:]),
		})

		// 从候选池中移除：将最后一个元素移到被抽中的位置，然后缩小切片
		// 这比 append(pool[:index], pool[index+1:]...) 高效得多：O(1) vs O(N)
		pool[index] = pool[len(pool)-1]
		pool = pool[:len(pool)-1]
	}

	// ========================================
	// 第六步：组装结果
	// ========================================
	return &LotteryResult{
		BlockHash:         normalizedHash,
		TotalParticipants: len(sorted),
		WinnerCount:       winnerCount,
		Winners:           winners,
	}, nil
}

// ==============================================================================
// 验证函数
// ==============================================================================

// Verify 独立验证抽奖结果
//
// 任何第三方都可以调用此函数，传入原始参与者列表和区块Hash，
// 验证公布的中奖名单是否与算法计算结果一致。
//
// 参数说明：
//
//   - participants []string : 原始参与者列表（与抽奖时使用的相同）
//   - blockHash    string   : 抽奖使用的区块哈希
//   - winnerCount  int      : 中奖人数
//   - claimedWinners []string : 被声称的中奖者列表（按抽取顺序排列）
//
// 返回值：
//
//   - bool  : true = 验证通过，false = 结果不匹配
//   - error : 参数错误或计算出错
func Verify(participants []string, blockHash string, winnerCount int, claimedWinners []string) (bool, error) {
	if len(claimedWinners) != winnerCount {
		return false, fmt.Errorf("claimedWinners length(%d) does not match winnerCount(%d)", len(claimedWinners), winnerCount)
	}

	// 用完全相同的算法重新计算
	result, err := Draw(participants, blockHash, winnerCount)
	if err != nil {
		return false, fmt.Errorf("failed to recalculate lottery result: %w", err)
	}

	// 逐个对比
	for i, w := range result.Winners {
		if w.Participant != claimedWinners[i] {
			return false, nil
		}
	}
	return true, nil
}

// ==============================================================================
// 辅助函数
// ==============================================================================

// PrintResult 格式化打印抽奖结果（方便调试和公示）
func PrintResult(result *LotteryResult) {
	fmt.Println("========================================")
	fmt.Println("  可验证公平抽奖结果")
	fmt.Println("========================================")
	fmt.Printf("区块哈希:   %s\n", result.BlockHash)
	fmt.Printf("参与总人数: %d\n", result.TotalParticipants)
	fmt.Printf("中奖人数:   %d\n", result.WinnerCount)
	fmt.Println("----------------------------------------")
	fmt.Println("中奖名单:")
	for _, w := range result.Winners {
		fmt.Printf("  #%03d | %s (排序后位置: %d)\n", w.DrawIndex+1, w.Participant, w.OriginalIndex)
	}
	fmt.Println("========================================")
}
