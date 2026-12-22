package service

import (
	"context"
	_ "embed"
	"encoding/json"
	"time"
)

// GroupProbeResult contains public model output only, never key or user identifiers.
type GroupProbeResult struct {
	ID         int64     `json:"id"`
	TaskID     string    `json:"task_id,omitempty"`
	GroupID    int64     `json:"group_id"`
	Model      string    `json:"model"`
	Mode       string    `json:"mode"`
	QuestionID string    `json:"question_id"`
	Status     string    `json:"status"`
	Text       string    `json:"text"`
	Tokens     *int64    `json:"tokens,omitempty"`
	ElapsedMS  int64     `json:"elapsed_ms"`
	CreatedAt  time.Time `json:"created_at"`
}

type GroupProbeRepository interface {
	Save(context.Context, *GroupProbeResult) error
	List(context.Context, int64, string, string) ([]GroupProbeResult, error)
}

const GroupProbeCandyQuestionID = "candy-shapes-v1"
const GroupProbePelicanQuestionID = "pelican-v1"

// Community candy prompt: https://github.com/haowang02/codex-candy-eval
const GroupProbeCandyPrompt = `不使用任何外部工具回答以下问题：
在一个黑色的袋子里放有三种口味的糖果，每种糖果有两种不同的形状（圆形和五角星形，不同的形状靠手感可以分辨）。现已知不同口味的糖和不同形状的数量统计如下表。参赛者需要在活动前决定摸出的糖果数目，那么，最少取出多少个糖果才能保证手中同时拥有不同形状的苹果味和桃子味的糖？（同时手中有圆形苹果味匹配五角星桃子味糖果，或者有圆形桃子味匹配五角星苹果味糖果都满足要求）

        苹果味  桃子味  西瓜味
圆形       7      9      8
五角星形   7      6      4
请先给出解题说明。
最后单独一行只输出最终答案：仅输出一个阿拉伯数字（可含小数点）或“整数/整数”形式的分数。不要输出单位、LaTeX、Markdown、标签或其他文字。`
const GroupProbePelicanPrompt = "请绘制一只骑自行车的鹈鹕，输出完整、可直接渲染的 SVG。要求：鹈鹕的大嘴和喉囊清晰可辨，两只脚分别放在脚踏上，自行车有完整的车架、两个车轮和车把；配上简洁明亮的户外背景。使用 viewBox=\"0 0 900 500\"，只返回 SVG 源码，不要使用外部图片、脚本或解释文字。"

type GroupProbeQuestion struct {
	ID             string `json:"id"`
	Mode           string `json:"mode"`
	Title          string `json:"title"`
	Prompt         string `json:"prompt"`
	StandardAnswer string `json:"standard_answer,omitempty"`
}

// Only user questions were imported from chatAI/reports/haiku-reasoning-specific-nine-20261208/requests.json.
// Reference answers were verified against independent-answer-verification.json.
// Experiment system prompts, credentials and model outputs are excluded.
//
//go:embed group_probe_reasoning.json
var groupProbeReasoningJSON []byte

var groupProbeQuestions = func() []GroupProbeQuestion {
	questions := []GroupProbeQuestion{
		{ID: GroupProbeCandyQuestionID, Mode: "candy", Title: "糖果测试", Prompt: GroupProbeCandyPrompt, StandardAnswer: "21"},
		{ID: GroupProbePelicanQuestionID, Mode: "pelican", Title: "鹈鹕测试", Prompt: GroupProbePelicanPrompt},
	}
	var reasoning []GroupProbeQuestion
	if err := json.Unmarshal(groupProbeReasoningJSON, &reasoning); err != nil {
		panic(err)
	}
	return append(questions, reasoning...)
}()

func GroupProbeQuestions() []GroupProbeQuestion {
	return append([]GroupProbeQuestion(nil), groupProbeQuestions...)
}

func GroupProbeQuestionByID(id string) (GroupProbeQuestion, bool) {
	for _, question := range groupProbeQuestions {
		if question.ID == id {
			return question, true
		}
	}
	return GroupProbeQuestion{}, false
}

// Reasoning tasks are private to their owner; they never enter shared history.
type GroupProbeTask struct {
	ID          string               `json:"id"`
	KeyID       int64                `json:"key_id"`
	GroupID     int64                `json:"group_id"`
	Model       string               `json:"model"`
	Status      string               `json:"status"`
	All         bool                 `json:"all"`
	Concurrency int                  `json:"concurrency"`
	Items       []GroupProbeTaskItem `json:"items"`
	UpdatedAt   time.Time            `json:"updated_at"`
}
type GroupProbeTaskItem struct {
	QuestionID string            `json:"question_id"`
	Status     string            `json:"status"`
	Text       string            `json:"text,omitempty"`
	Result     *GroupProbeResult `json:"result,omitempty"`
}
type GroupProbeTaskRepository interface {
	SaveTask(context.Context, int64, *GroupProbeTask) error
	GetTask(context.Context, int64, int64) (*GroupProbeTask, error)
}

// Page queries preserve owner isolation for private reasoning records.
type GroupProbeHistoryQuery struct {
	UserID, KeyID, GroupID    int64
	Model, QuestionID, Cursor string
	Limit                     int
}
type GroupProbeHistoryPage struct {
	Items      []GroupProbeResult `json:"items"`
	NextCursor string             `json:"next_cursor"`
	HasMore    bool               `json:"has_more"`
}
type GroupProbeHistoryRepository interface {
	SavePrivateResult(context.Context, int64, int64, string, *GroupProbeResult) error
	HistoryPage(context.Context, GroupProbeHistoryQuery) (GroupProbeHistoryPage, error)
}
