package robot

import "github.com/aq35/go-status-write-vs-read-lab/robot/fsm"

// TaskState はタスクの直交状態。
type TaskState string

const (
	TaskIdle    TaskState = "IDLE"
	TaskMoving  TaskState = "MOVING"
	TaskTalking TaskState = "TALKING"
)

// TaskEvent はタスク状態へのイベント。
type TaskEvent string

const (
	EvStartMove     TaskEvent = "START_MOVE"
	EvArrive        TaskEvent = "ARRIVE"
	EvStartTalk     TaskEvent = "START_TALK"
	EvEndTalk       TaskEvent = "END_TALK"
	EvMoveInhibited TaskEvent = "MOVE_INHIBITED" // Arbiter が移動を禁止した（内部イベント）
	EvTalkInhibited TaskEvent = "TALK_INHIBITED" // Arbiter が発話を禁止した（内部イベント）
)

func moveAllowed(r Restrictions) bool { return !r.DenyMove }
func talkAllowed(r Restrictions) bool { return !r.DenyTalk }

// TaskTransitions はタスク状態の遷移テーブル。
// ガード条件のコンテキストは Arbiter が決めた現在の行動制限。
var TaskTransitions = []fsm.Transition[TaskState, TaskEvent, Restrictions]{
	{From: TaskIdle, Event: EvStartMove, Guard: moveAllowed, To: TaskMoving},
	{From: TaskMoving, Event: EvArrive, To: TaskIdle},
	{From: TaskMoving, Event: EvMoveInhibited, To: TaskIdle},

	{From: TaskIdle, Event: EvStartTalk, Guard: talkAllowed, To: TaskTalking},
	{From: TaskTalking, Event: EvEndTalk, To: TaskIdle},
	{From: TaskTalking, Event: EvTalkInhibited, To: TaskIdle},
}

// Inhibition は「この制限が有効になったら、タスクにこのイベントを送る」という宣言。
type Inhibition struct {
	Denied func(Restrictions) bool
	Event  TaskEvent
}

// TaskInhibitions は行動制限からタスクへの強制イベントの対応表。
// 新しい制限（例: 腕の動作禁止）を足すときはここに 1 行足す。
var TaskInhibitions = []Inhibition{
	{Denied: func(r Restrictions) bool { return r.DenyMove }, Event: EvMoveInhibited},
	{Denied: func(r Restrictions) bool { return r.DenyTalk }, Event: EvTalkInhibited},
}
