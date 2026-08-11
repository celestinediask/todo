package main

import (
	"encoding/json"
	"fmt"
	"html/template"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Priority string
type RepeatType string

const (
	PriorityLow    Priority = "low"
	PriorityMedium Priority = "medium"
	PriorityHigh   Priority = "high"

	RepeatNone    RepeatType = "none"
	RepeatDaily   RepeatType = "daily"
	RepeatWeekly  RepeatType = "weekly"
	RepeatMonthly RepeatType = "monthly"
	RepeatYearly  RepeatType = "yearly"
)

type TodoItem struct {
	ID         int        `json:"id"`
	Title      string     `json:"title"`
	Completed  bool       `json:"completed"`
	Priority   Priority   `json:"priority"`
	RepeatType RepeatType `json:"repeat_type"`
	RepeatDays []int      `json:"repeat_days"`
	DueDate    string     `json:"due_date"`
	CreatedAt  time.Time  `json:"created_at"`
}

type TodoStore struct {
	mu       sync.Mutex
	items    []TodoItem
	nextID   int
	filePath string
}

func NewTodoStore(filePath string) (*TodoStore, error) {
	store := &TodoStore{
		filePath: filePath,
		nextID:   1,
		items:    []TodoItem{},
	}
	_ = store.load()
	return store, nil
}

func (s *TodoStore) load() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	data, err := os.ReadFile(s.filePath)
	if err != nil {
		return err
	}

	err = json.Unmarshal(data, &s.items)
	if err != nil {
		return err
	}

	for _, item := range s.items {
		if item.ID >= s.nextID {
			s.nextID = item.ID + 1
		}
	}
	return nil
}

func (s *TodoStore) save() error {
	data, err := json.MarshalIndent(s.items, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.filePath, data, 0644)
}

func (s *TodoStore) GetAll() []TodoItem {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := make([]TodoItem, len(s.items))
	copy(result, s.items)
	return result
}

func (s *TodoStore) Add(title string, priority Priority, repeatType RepeatType, repeatDays []int, dueDate string) TodoItem {
	s.mu.Lock()
	defer s.mu.Unlock()

	if priority == "" {
		priority = PriorityMedium
	}
	if repeatType == "" {
		repeatType = RepeatNone
	}

	item := TodoItem{
		ID:         s.nextID,
		Title:      title,
		Completed:  false,
		Priority:   priority,
		RepeatType: repeatType,
		RepeatDays: repeatDays,
		DueDate:    dueDate,
		CreatedAt:  time.Now(),
	}
	s.nextID++
	s.items = append(s.items, item)
	_ = s.save()
	return item
}

func (s *TodoStore) Toggle(id int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i := range s.items {
		if s.items[i].ID == id {
			s.items[i].Completed = !s.items[i].Completed
			_ = s.save()
			return true
		}
	}
	return false
}

func (s *TodoStore) Delete(id int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i := range s.items {
		if s.items[i].ID == id {
			s.items = append(s.items[:i], s.items[i+1:]...)
			_ = s.save()
			return true
		}
	}
	return false
}

func (s *TodoStore) ClearCompleted() {
	s.mu.Lock()
	defer s.mu.Unlock()

	active := []TodoItem{}
	for _, item := range s.items {
		if !item.Completed {
			active = append(active, item)
		}
	}
	s.items = active
	_ = s.save()
}

func (s *TodoStore) SaveTodayStatus(todayTasks []TodoItem) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	dirName := "exports"
	_ = os.MkdirAll(dirName, 0755)

	dateStr := time.Now().Format("2006-01-02")
	fileName := fmt.Sprintf("%s/%s.md", dirName, dateStr)

	var builder strings.Builder
	builder.WriteString(fmt.Sprintf("# %s\n\n", dateStr))
	if len(todayTasks) == 0 {
		builder.WriteString("No tasks for today.\n")
	} else {
		for _, task := range todayTasks {
			check := " "
			if task.Completed {
				check = "x"
			}
			builder.WriteString(fmt.Sprintf("- [%s] %s\n", check, task.Title))
		}
	}

	err := os.WriteFile(fileName, []byte(builder.String()), 0644)
	if err != nil {
		return "", err
	}
	return fileName, nil
}

const htmlTemplate = `<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>Go Tasks - Today, Priorities & Calendar</title>
    <style>
        :root {
            --bg-color: #0f172a;
            --card-bg: #1e293b;
            --accent: #38bdf8;
            --accent-hover: #0284c7;
            --text-main: #f8fafc;
            --text-muted: #94a3b8;
            --border: #334155;
            --danger: #f43f5e;
            --warning: #f59e0b;
            --success: #10b981;
            --prio-low: #10b981;
            --prio-medium: #f59e0b;
            --prio-high: #f43f5e;
        }
        * { box-sizing: border-box; margin: 0; padding: 0; font-family: 'Segoe UI', system-ui, -apple-system, sans-serif; }
        body {
            background-color: var(--bg-color);
            color: var(--text-main);
            display: flex;
            justify-content: center;
            align-items: flex-start;
            min-height: 100vh;
            padding: 30px 20px;
        }
        .app-container {
            width: 100%;
            max-width: 950px;
            background: var(--card-bg);
            border-radius: 16px;
            box-shadow: 0 20px 25px -5px rgba(0, 0, 0, 0.5), 0 8px 10px -6px rgba(0, 0, 0, 0.3);
            border: 1px solid var(--border);
            overflow: hidden;
        }
        .header {
            padding: 20px 24px;
            border-bottom: 1px solid var(--border);
            display: flex;
            justify-content: space-between;
            align-items: center;
        }
        .header-title-container {
            display: flex;
            align-items: center;
            gap: 28px;
        }
        .header h1 {
            font-size: 1.6rem;
            font-weight: 700;
            background: linear-gradient(135deg, #38bdf8, #818cf8);
            -webkit-background-clip: text;
            -webkit-text-fill-color: transparent;
        }
        .header-date {
            font-size: 0.9rem;
            font-weight: 700;
            color: var(--accent);
            letter-spacing: 0.8px;
            background: rgba(56, 189, 248, 0.1);
            padding: 5px 12px;
            border-radius: 8px;
            border: 1px solid rgba(56, 189, 248, 0.2);
            text-transform: uppercase;
        }
        .nav-tabs {
            display: flex;
            gap: 6px;
            background: #0f172a;
            padding: 4px;
            border-radius: 10px;
            border: 1px solid var(--border);
        }
        .tab-btn {
            background: transparent;
            border: none;
            color: var(--text-muted);
            padding: 8px 14px;
            border-radius: 8px;
            font-weight: 600;
            font-size: 0.85rem;
            cursor: pointer;
            transition: all 0.2s;
        }
        .tab-btn.active {
            background: var(--accent);
            color: #0f172a;
        }
        .form-section {
            padding: 20px 24px;
            background: #162032;
            border-bottom: 1px solid var(--border);
            display: flex;
            flex-direction: column;
            gap: 12px;
        }
        .form-row {
            display: flex;
            gap: 10px;
            flex-wrap: wrap;
            align-items: center;
        }
        input[type="text"], input[type="date"], select {
            background: #0f172a;
            border: 1px solid var(--border);
            border-radius: 8px;
            padding: 10px 14px;
            color: var(--text-main);
            font-size: 0.9rem;
            outline: none;
        }
        input[type="text"] { flex: 2; min-width: 220px; }
        input[type="date"] { flex: 1; min-width: 140px; color-scheme: dark; }
        select { flex: 1; min-width: 130px; }

        .days-selector {
            display: none;
            gap: 4px;
            align-items: center;
            background: #0f172a;
            padding: 4px 8px;
            border-radius: 8px;
            border: 1px solid var(--border);
        }
        .day-chip {
            width: 26px;
            height: 26px;
            border-radius: 6px;
            background: #1e293b;
            color: var(--text-muted);
            font-size: 0.75rem;
            font-weight: 700;
            display: flex;
            align-items: center;
            justify-content: center;
            cursor: pointer;
            user-select: none;
        }
        .day-chip.selected {
            background: var(--accent);
            color: #0f172a;
        }

        button.btn-add {
            background: var(--accent);
            color: #0f172a;
            border: none;
            border-radius: 50%;
            width: 40px;
            height: 40px;
            font-size: 1.2rem;
            font-weight: 600;
            cursor: pointer;
            transition: background 0.2s, transform 0.1s;
            display: flex;
            align-items: center;
            justify-content: center;
            padding: 0;
        }
        button.btn-add:hover { background: var(--accent-hover); transform: scale(1.05); }

        button.btn-submit-task {
            background: var(--accent);
            color: #0f172a;
            font-weight: 600;
            border: none;
            border-radius: 8px;
            padding: 10px 16px;
            cursor: pointer;
            transition: opacity 0.2s, background 0.2s;
        }
        button.btn-submit-task:disabled {
            opacity: 0.4;
            cursor: not-allowed;
            background: var(--border);
            color: var(--text-muted);
        }

        button.btn-clear-form {
            background: transparent;
            color: var(--text-muted);
            border: 1px solid var(--border);
            border-radius: 8px;
            padding: 10px 16px;
            font-weight: 500;
            cursor: pointer;
            transition: background 0.2s, color 0.2s;
            white-space: nowrap;
        }
        button.btn-clear-form:hover {
            background: var(--border);
            color: var(--text-main);
        }

        .btn-save-today {
            background: rgba(16, 185, 129, 0.15);
            color: var(--success);
            border: 1px solid rgba(16, 185, 129, 0.3);
            border-radius: 50%;
            width: 36px;
            height: 36px;
            font-size: 1.1rem;
            cursor: pointer;
            transition: all 0.2s;
            display: flex;
            align-items: center;
            justify-content: center;
            padding: 0;
        }
        .btn-save-today:hover {
            background: var(--success);
            color: #0f172a;
            transform: scale(1.05);
        }

        .view-panel { display: none; padding: 24px; }
        .view-panel.active { display: block; }

        /* List View */
        .todo-list { list-style: none; display: flex; flex-direction: column; gap: 10px; }
        .todo-item {
            background: #151e2e;
            border: 1px solid var(--border);
            border-left: 5px solid var(--border);
            border-radius: 10px;
            padding: 14px 16px;
            display: flex;
            align-items: center;
            justify-content: space-between;
            transition: all 0.2s;
        }
        .todo-item.prio-high { border-left-color: var(--prio-high); }
        .todo-item.prio-medium { border-left-color: var(--prio-medium); }
        .todo-item.prio-low { border-left-color: var(--prio-low); }

        .todo-left { display: flex; align-items: center; gap: 14px; flex: 1; }
        .checkbox-btn {
            width: 22px;
            height: 22px;
            border-radius: 6px;
            border: 2px solid var(--text-muted);
            display: flex;
            align-items: center;
            justify-content: center;
            cursor: pointer;
            transition: all 0.2s;
        }
        .todo-item.completed .checkbox-btn {
            background: var(--success);
            border-color: var(--success);
        }
        .todo-item.completed .checkbox-btn::after {
            content: '✓';
            color: white;
            font-size: 13px;
            font-weight: bold;
        }
        .todo-details { display: flex; flex-direction: column; gap: 4px; }
        .todo-title { font-size: 1rem; color: var(--text-main); font-weight: 500; }
        .todo-item.completed .todo-title { text-decoration: line-through; color: var(--text-muted); }
        .todo-meta { display: flex; gap: 10px; font-size: 0.8rem; color: var(--text-muted); align-items: center; flex-wrap: wrap; }
        
        .prio-tag {
            font-size: 0.75rem;
            padding: 2px 8px;
            border-radius: 6px;
            font-weight: 600;
            text-transform: uppercase;
        }
        .prio-tag.high { background: rgba(244, 63, 94, 0.15); color: var(--prio-high); }
        .prio-tag.medium { background: rgba(245, 158, 11, 0.15); color: var(--prio-medium); }
        .prio-tag.low { background: rgba(16, 185, 129, 0.15); color: var(--prio-low); }

        .repeat-badge {
            background: rgba(56, 189, 248, 0.15);
            color: var(--accent);
            font-size: 0.75rem;
            padding: 2px 8px;
            border-radius: 6px;
            font-weight: 600;
        }

        .btn-delete {
            background: transparent;
            border: none;
            color: var(--text-muted);
            cursor: pointer;
            font-size: 1.3rem;
            padding: 4px 8px;
            border-radius: 6px;
        }
        .btn-delete:hover { color: var(--danger); }

        /* Fixed Calendar Header */
        .calendar-header {
            display: grid;
            grid-template-columns: 140px 100px 1fr;
            align-items: center;
            margin-bottom: 20px;
            background: #111827;
            padding: 10px 16px;
            border-radius: 12px;
            border: 1px solid var(--border);
        }
        .cal-month-box {
            font-size: 1.2rem;
            font-weight: 700;
            color: var(--text-main);
        }
        .cal-year-box {
            font-size: 1.1rem;
            font-weight: 700;
            color: var(--accent);
            background: rgba(56, 189, 248, 0.1);
            padding: 4px 10px;
            border-radius: 6px;
            width: fit-content;
        }
        .cal-nav-buttons {
            display: flex;
            gap: 8px;
            justify-content: flex-end;
        }

        .calendar-grid {
            display: grid;
            grid-template-columns: repeat(7, 1fr);
            gap: 8px;
        }
        .cal-day-name {
            text-align: center;
            font-size: 0.85rem;
            font-weight: 600;
            color: var(--text-muted);
            padding-bottom: 8px;
        }
        .cal-cell {
            background: #111827;
            border: 1px solid var(--border);
            border-radius: 10px;
            height: 95px;
            max-height: 95px;
            padding: 5px;
            display: flex;
            flex-direction: column;
            cursor: pointer;
            transition: border-color 0.2s, background 0.2s;
        }
        .cal-cell:hover:not(.empty) {
            background: #1e293b;
            border-color: var(--accent);
        }
        .cal-cell.empty { background: transparent; border-color: transparent; cursor: default; }
        .cal-cell-num {
            font-size: 0.8rem;
            font-weight: 700;
            color: var(--text-muted);
            margin-bottom: 4px;
        }
        .cal-cell.today { border-color: var(--accent); }
        .cal-cell.today .cal-cell-num { color: var(--accent); }

        .cal-task-container {
            display: flex;
            flex-direction: column;
            gap: 2px;
            flex: 1;
            overflow: hidden;
        }
        .cal-task-chip {
            font-size: 0.65rem;
            padding: 1px 4px;
            border-radius: 3px;
            background: #1e293b;
            color: var(--text-main);
            border-left: 3px solid var(--accent);
            white-space: nowrap;
            overflow: hidden;
            text-overflow: ellipsis;
            line-height: 1.2;
        }
        .cal-task-chip.prio-high { border-left-color: var(--prio-high); }
        .cal-task-chip.prio-medium { border-left-color: var(--prio-medium); }
        .cal-task-chip.prio-low { border-left-color: var(--prio-low); }

        .cal-lines-container {
            display: flex;
            flex-direction: column;
            gap: 3px;
            justify-content: center;
            flex: 1;
            padding: 2px 0;
        }
        .cal-prio-line {
            height: 4px;
            border-radius: 2px;
            width: 100%;
        }
        .cal-prio-line.prio-high { background-color: var(--prio-high); }
        .cal-prio-line.prio-medium { background-color: var(--prio-medium); }
        .cal-prio-line.prio-low { background-color: var(--prio-low); }

        /* Notification Banner */
        .toast-notification {
            display: none;
            position: fixed;
            bottom: 20px; right: 20px;
            background: #10b981;
            color: #0f172a;
            padding: 12px 20px;
            border-radius: 10px;
            font-weight: 600;
            box-shadow: 0 10px 15px -3px rgba(0,0,0,0.4);
            z-index: 2000;
            animation: fadeIn 0.3s;
        }

        /* Modal Overlay */
        .modal-overlay {
            display: none;
            position: fixed;
            top: 0; left: 0; right: 0; bottom: 0;
            background: rgba(0, 0, 0, 0.7);
            backdrop-filter: blur(4px);
            z-index: 1000;
            align-items: center;
            justify-content: center;
            padding: 20px;
        }
        .modal-overlay.active { display: flex; }
        .modal-content {
            background: var(--card-bg);
            border: 1px solid var(--border);
            border-radius: 16px;
            width: 100%;
            max-width: 500px;
            box-shadow: 0 25px 50px -12px rgba(0, 0, 0, 0.5);
            overflow: hidden;
            display: flex;
            flex-direction: column;
            max-height: 80vh;
        }
        .modal-header {
            padding: 16px 20px;
            background: #111827;
            border-bottom: 1px solid var(--border);
            display: flex;
            justify-content: space-between;
            align-items: center;
        }
        .modal-header h3 { font-size: 1.1rem; color: var(--text-main); }
        .modal-close {
            background: none;
            border: none;
            color: var(--text-muted);
            font-size: 1.4rem;
            cursor: pointer;
        }
        .modal-close:hover { color: var(--danger); }
        .modal-body {
            padding: 20px;
            overflow-y: auto;
        }

        .footer {
            padding: 16px 24px;
            background: #111827;
            display: flex;
            justify-content: space-between;
            align-items: center;
            font-size: 0.85rem;
            color: var(--text-muted);
            border-top: 1px solid var(--border);
        }
        .empty-state { text-align: center; padding: 40px 0; color: var(--text-muted); }
    </style>
</head>
<body>
    <div class="app-container">
        <div class="header">
            <div class="header-title-container">
                <h1>Go Tasks</h1>
                <div class="header-date" id="header-today-date"></div>
            </div>
            <div style="display: flex; gap: 16px; align-items: center;">
                <div class="nav-tabs">
                    <button class="tab-btn active" id="tab-btn-today" onclick="switchTab(event, 'today')">Today</button>
                    <button class="tab-btn" onclick="switchTab(event, 'list')">All Tasks</button>
                    <button class="tab-btn" onclick="switchTab(event, 'calendar')">Calendar</button>
                </div>
                <button class="btn-add" onclick="openAddTaskModal()" title="Add Task">+</button>
            </div>
        </div>

        <!-- Today View (Default) -->
        <div id="view-today" class="view-panel active">
            <div style="display: flex; justify-content: space-between; align-items: center; margin-bottom: 16px;">
                <h3 style="font-size: 1.1rem; color: var(--text-main);">Today's Overview</h3>
                <div style="display: flex; gap: 8px; align-items: center;">
                    <button class="btn-save-today" style="background: rgba(56, 189, 248, 0.15); color: var(--accent); border-color: rgba(56, 189, 248, 0.3);" onclick="openExportsFolder()" title="Open Exports Folder">📁</button>
                    <button class="btn-save-today" onclick="saveTodayStatus()" title="Save Today's Status">📥</button>
                </div>
            </div>
            <ul class="todo-list" id="list-today"></ul>
        </div>

        <!-- List View -->
        <div id="view-list" class="view-panel">
            <ul class="todo-list" id="list-all"></ul>
        </div>

        <!-- Calendar View -->
        <div id="view-calendar" class="view-panel">
            <div class="calendar-header">
                <div class="cal-month-box" id="cal-display-month">Month</div>
                <div class="cal-year-box" id="cal-display-year">Year</div>
                <div class="cal-nav-buttons">
                    <button class="tab-btn" onclick="goToTodayMonth()">Today</button>
                    <button class="tab-btn" onclick="changeMonth(-1)">&lt; Prev</button>
                    <button class="tab-btn" onclick="changeMonth(1)">Next &gt;</button>
                </div>
            </div>
            <div class="calendar-grid" id="calendar-grid"></div>
        </div>

        </div>
    </div>

    <div class="toast-notification" id="toast">Saved today's tasks to file!</div>

    <!-- Modal Popup for Add Task -->
    <div class="modal-overlay" id="add-task-modal" onclick="closeAddTaskModal(event)">
        <div class="modal-content" onclick="event.stopPropagation()">
            <div class="modal-header">
                <h3>Add New Task</h3>
                <button class="modal-close" onclick="closeAddTaskModal()">&times;</button>
            </div>
            <div class="modal-body">
                <div class="form-section" style="border: none; padding: 0; background: transparent;">
                    <div class="form-row" style="flex-direction: column; gap: 12px;">
                        <input type="text" id="todo-title" placeholder="Task title..." oninput="updateSubmitButtonState()" onkeypress="if(event.key==='Enter') addTodo()">
                        <div style="display: flex; gap: 10px;">
                            <select id="todo-priority" style="flex: 1;">
                                <option value="low" selected>Low Priority</option>
                                <option value="medium">Medium Priority</option>
                                <option value="high">High Priority</option>
                            </select>
                            <input type="date" id="todo-date" style="flex: 1;">
                        </div>
                        <div style="display: flex; flex-direction: column; gap: 10px;">
                            <select id="todo-repeat" onchange="handleRepeatChange()">
                                <option value="none">No Repeat</option>
                                <option value="daily">Daily</option>
                                <option value="weekly">Weekly</option>
                                <option value="monthly">Monthly</option>
                                <option value="yearly">Yearly</option>
                            </select>
                            <div class="days-selector" id="days-selector">
                                <span style="font-size: 0.8rem; color: var(--text-muted); margin-right: 4px;">Days:</span>
                                <div class="day-chip" onclick="toggleDay(0, this)">S</div>
                                <div class="day-chip" onclick="toggleDay(1, this)">M</div>
                                <div class="day-chip" onclick="toggleDay(2, this)">T</div>
                                <div class="day-chip" onclick="toggleDay(3, this)">W</div>
                                <div class="day-chip" onclick="toggleDay(4, this)">T</div>
                                <div class="day-chip" onclick="toggleDay(5, this)">F</div>
                                <div class="day-chip" onclick="toggleDay(6, this)">S</div>
                            </div>
                        </div>
                    </div>
                    <div style="display: flex; justify-content: flex-end; gap: 10px; margin-top: 20px;">
                        <button class="btn-clear-form" onclick="clearForm()">Clear</button>
                        <button class="btn-submit-task" id="btn-submit-task" disabled onclick="addTodo()">Add Task</button>
                    </div>
                </div>
            </div>
        </div>
    </div>

    <!-- Modal Popup for Day Details -->
    <div class="modal-overlay" id="modal-overlay" onclick="closeModal(event)">
        <div class="modal-content" onclick="event.stopPropagation()">
            <div class="modal-header">
                <h3 id="modal-title">Tasks for Date</h3>
                <button class="modal-close" onclick="closeModal()">&times;</button>
            </div>
            <div class="modal-body">
                <ul class="todo-list" id="modal-task-list"></ul>
            </div>
        </div>
    </div>

    <script>
        let allTodos = [];
        let currentTab = 'today';
        let calDate = new Date();
        let selectedDays = [];

        function updateHeaderDate() {
            const now = new Date();
            const year = now.getFullYear();
            const monthPadded = String(now.getMonth() + 1).padStart(2, '0');
            const dayPadded = String(now.getDate()).padStart(2, '0');
            
            const monthNamesCaps = ["JAN", "FEB", "MAR", "APR", "MAY", "JUN", "JUL", "AUG", "SEP", "OCT", "NOV", "DEC"];
            const dayNamesCaps = ["SUN", "MON", "TUE", "WED", "THU", "FRI", "SAT"];

            const monthStr = monthNamesCaps[now.getMonth()];
            const dayStr = dayNamesCaps[now.getDay()];

            const formattedDate = year + '-' + monthPadded + '-' + dayPadded + ' ' + monthStr + ' ' + dayStr;
            document.getElementById('header-today-date').textContent = formattedDate;
        }

        function updateSubmitButtonState() {
            const titleVal = document.getElementById('todo-title').value.trim();
            const btn = document.getElementById('btn-submit-task');
            if (btn) {
                btn.disabled = (titleVal === '');
            }
        }

        function clearForm() {
            document.getElementById('todo-title').value = '';
            document.getElementById('todo-priority').value = 'low';
            document.getElementById('todo-date').value = '';
            document.getElementById('todo-repeat').value = 'none';
            selectedDays = [];
            document.querySelectorAll('.day-chip').forEach(chip => chip.classList.remove('selected'));
            handleRepeatChange();
            updateSubmitButtonState();
        }

        updateHeaderDate();
        clearForm();

        async function fetchTodos() {
            const res = await fetch('/api/todos');
            allTodos = await res.json();
            renderCurrentView();
        }

        function handleRepeatChange() {
            const val = document.getElementById('todo-repeat').value;
            const selector = document.getElementById('days-selector');
            if (val === 'weekly' || val === 'daily') {
                selector.style.display = 'flex';
            } else {
                selector.style.display = 'none';
            }
        }

        function toggleDay(dayNum, el) {
            if (selectedDays.includes(dayNum)) {
                selectedDays = selectedDays.filter(d => d !== dayNum);
                el.classList.remove('selected');
            } else {
                selectedDays.push(dayNum);
                el.classList.add('selected');
            }
        }

        function switchTab(event, tab) {
            currentTab = tab;
            document.querySelectorAll('.tab-btn').forEach(btn => btn.classList.remove('active'));
            if (event && event.target) {
                event.target.classList.add('active');
            }
            
            document.querySelectorAll('.view-panel').forEach(p => p.classList.remove('active'));
            document.getElementById('view-' + tab).classList.add('active');
            
            renderCurrentView();
        }

        function isTaskForDate(todo, targetDate) {
            const tDateStr = targetDate.toISOString().split('T')[0];
            const targetDay = targetDate.getDay();
            const targetDayOfMonth = targetDate.getDate();
            const targetMonth = targetDate.getMonth();

            const isToday = (tDateStr === new Date().toISOString().split('T')[0]);
            if (!todo.due_date && isToday) return true;

            if (todo.due_date === tDateStr) return true;

            if (todo.repeat_type === 'daily') {
                if (todo.repeat_days && todo.repeat_days.length > 0) {
                    return todo.repeat_days.includes(targetDay);
                }
                return true;
            }

            if (todo.repeat_type === 'weekly') {
                if (todo.repeat_days && todo.repeat_days.length > 0) {
                    return todo.repeat_days.includes(targetDay);
                }
                if (todo.due_date) {
                    const d = new Date(todo.due_date + 'T00:00:00');
                    return d.getDay() === targetDay;
                }
            }

            if (todo.repeat_type === 'monthly') {
                if (todo.due_date) {
                    const d = new Date(todo.due_date + 'T00:00:00');
                    return d.getDate() === targetDayOfMonth;
                }
            }

            if (todo.repeat_type === 'yearly') {
                if (todo.due_date) {
                    const d = new Date(todo.due_date + 'T00:00:00');
                    return d.getDate() === targetDayOfMonth && d.getMonth() === targetMonth;
                }
            }

            return false;
        }

        function renderCurrentView() {
            const today = new Date();

            if (currentTab === 'today') {
                const todayTodos = allTodos.filter(t => isTaskForDate(t, today));
                renderList(todayTodos, 'list-today');
            } else if (currentTab === 'list') {
                renderList(allTodos, 'list-all');
            } else if (currentTab === 'calendar') {
                renderCalendar();
            }
        }

        function renderList(todos, elementId) {
            const container = document.getElementById(elementId);
            container.innerHTML = '';

            if (todos.length === 0) {
                container.innerHTML = '<div class="empty-state">No tasks for this view.</div>';
                return;
            }

            todos.forEach(todo => {
                const li = document.createElement('li');
                li.className = 'todo-item prio-' + todo.priority + (todo.completed ? ' completed' : '');
                
                const leftDiv = document.createElement('div');
                leftDiv.className = 'todo-left';

                const cbBtn = document.createElement('div');
                cbBtn.className = 'checkbox-btn';
                cbBtn.onclick = () => toggleTodo(todo.id);

                const detailsDiv = document.createElement('div');
                detailsDiv.className = 'todo-details';

                const titleSpan = document.createElement('span');
                titleSpan.className = 'todo-title';
                titleSpan.textContent = todo.title;

                const metaDiv = document.createElement('div');
                metaDiv.className = 'todo-meta';

                const prioTag = document.createElement('span');
                prioTag.className = 'prio-tag ' + todo.priority;
                prioTag.textContent = todo.priority;
                metaDiv.appendChild(prioTag);

                if (todo.repeat_type && todo.repeat_type !== 'none') {
                    const rBadge = document.createElement('span');
                    rBadge.className = 'repeat-badge';
                    let rText = todo.repeat_type.toUpperCase();
                    if (todo.repeat_days && todo.repeat_days.length > 0) {
                        const dayNames = ["SUN", "MON", "TUE", "WED", "THU", "FRI", "SAT"];
                        rText += ' (' + todo.repeat_days.map(d => dayNames[d]).join(',') + ')';
                    }
                    rBadge.textContent = '🔄 ' + rText;
                    metaDiv.appendChild(rBadge);
                }

                if (todo.due_date) {
                    const dateSpan = document.createElement('span');
                    dateSpan.textContent = '📅 ' + todo.due_date;
                    metaDiv.appendChild(dateSpan);
                }

                detailsDiv.appendChild(titleSpan);
                detailsDiv.appendChild(metaDiv);

                leftDiv.appendChild(cbBtn);
                leftDiv.appendChild(detailsDiv);

                const delBtn = document.createElement('button');
                delBtn.className = 'btn-delete';
                delBtn.innerHTML = '&times;';
                delBtn.onclick = () => deleteTodo(todo.id);

                li.appendChild(leftDiv);
                li.appendChild(delBtn);
                container.appendChild(li);
            });
        }

        function renderCalendar() {
            const grid = document.getElementById('calendar-grid');
            grid.innerHTML = '';

            const year = calDate.getFullYear();
            const month = calDate.getMonth();

            const monthNames = ["January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"];
            
            document.getElementById('cal-display-month').textContent = monthNames[month];
            document.getElementById('cal-display-year').textContent = year;

            const days = ["Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"];
            days.forEach(d => {
                const div = document.createElement('div');
                div.className = 'cal-day-name';
                div.textContent = d;
                grid.appendChild(div);
            });

            const firstDay = new Date(year, month, 1).getDay();
            const daysInMonth = new Date(year, month + 1, 0).getDate();
            const todayStr = new Date().toISOString().split('T')[0];

            for (let i = 0; i < firstDay; i++) {
                const cell = document.createElement('div');
                cell.className = 'cal-cell empty';
                grid.appendChild(cell);
            }

            for (let day = 1; day <= daysInMonth; day++) {
                const cell = document.createElement('div');
                const dayPadded = String(day).padStart(2, '0');
                const monthPadded = String(month + 1).padStart(2, '0');
                const dateStr = year + '-' + monthPadded + '-' + dayPadded;
                
                cell.className = 'cal-cell' + (dateStr === todayStr ? ' today' : '');
                cell.innerHTML = '<div class="cal-cell-num">' + day + '</div>';

                const dayTasks = allTodos.filter(t => (!t.repeat_type || t.repeat_type === 'none') && t.due_date === dateStr);

                cell.onclick = () => openDayModal(dateStr, dayTasks);

                if (dayTasks.length > 4) {
                    const linesContainer = document.createElement('div');
                    linesContainer.className = 'cal-lines-container';

                    dayTasks.slice(0, 5).forEach(t => {
                        const line = document.createElement('div');
                        line.className = 'cal-prio-line prio-' + t.priority;
                        linesContainer.appendChild(line);
                    });

                    cell.appendChild(linesContainer);
                } else {
                    const taskContainer = document.createElement('div');
                    taskContainer.className = 'cal-task-container';

                    dayTasks.forEach(t => {
                        const chip = document.createElement('div');
                        chip.className = 'cal-task-chip prio-' + t.priority;
                        chip.textContent = t.title;
                        taskContainer.appendChild(chip);
                    });

                    cell.appendChild(taskContainer);
                }

                grid.appendChild(cell);
            }
        }

        async function openExportsFolder() {
            await fetch('/api/exports/open', { method: 'POST' });
        }

        async function saveTodayStatus() {
            const today = new Date();
            const todayTasks = allTodos.filter(t => isTaskForDate(t, today));

            const res = await fetch('/api/todos/save-today', {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify(todayTasks)
            });

            if (res.ok) {
                const data = await res.json();
                showToast('Saved status to ' + data.file);
            }
        }

        function showToast(msg) {
            const toast = document.getElementById('toast');
            toast.textContent = msg;
            toast.style.display = 'block';
            setTimeout(() => { toast.style.display = 'none'; }, 3000);
        }

        function openDayModal(dateStr, dayTasks) {
            document.getElementById('modal-title').textContent = 'Tasks for ' + dateStr;
            renderList(dayTasks, 'modal-task-list');
            document.getElementById('modal-overlay').classList.add('active');
        }

        function closeModal(e) {
            if (!e || e.target.id === 'modal-overlay' || e.target.classList.contains('modal-close')) {
                document.getElementById('modal-overlay').classList.remove('active');
            }
        }

        function changeMonth(delta) {
            calDate.setMonth(calDate.getMonth() + delta);
            renderCalendar();
        }

        function goToTodayMonth() {
            calDate = new Date();
            renderCalendar();
        }

        function openAddTaskModal() {
            clearForm();
            document.getElementById('add-task-modal').classList.add('active');
        }

        function closeAddTaskModal(e) {
            if (!e || e.target.id === 'add-task-modal' || e.target.classList.contains('modal-close')) {
                document.getElementById('add-task-modal').classList.remove('active');
            }
        }

        async function addTodo() {
            const titleInput = document.getElementById('todo-title');
            const prioInput = document.getElementById('todo-priority');
            const dateInput = document.getElementById('todo-date');
            const repeatInput = document.getElementById('todo-repeat');

            const title = titleInput.value.trim();
            if (!title) return;

            const res = await fetch('/api/todos', {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({
                    title: title,
                    priority: prioInput.value,
                    due_date: dateInput.value,
                    repeat_type: repeatInput.value,
                    repeat_days: selectedDays
                })
            });

            if (res.ok) {
                clearForm();
                closeAddTaskModal();
                fetchTodos();
            }
        }

        async function toggleTodo(id) {
            await fetch('/api/todos/toggle?id=' + id, { method: 'POST' });
            fetchTodos();
            const activeModalTitle = document.getElementById('modal-title').textContent;
            if (activeModalTitle.startsWith('Tasks for ')) {
                const dateStr = activeModalTitle.replace('Tasks for ', '');
                const dayTasks = allTodos.filter(t => (!t.repeat_type || t.repeat_type === 'none') && t.due_date === dateStr);
                renderList(dayTasks, 'modal-task-list');
            }
        }

        async function deleteTodo(id) {
            await fetch('/api/todos/delete?id=' + id, { method: 'POST' });
            fetchTodos();
            const activeModalTitle = document.getElementById('modal-title').textContent;
            if (activeModalTitle.startsWith('Tasks for ')) {
                const dateStr = activeModalTitle.replace('Tasks for ', '');
                const dayTasks = allTodos.filter(t => (!t.repeat_type || t.repeat_type === 'none') && t.due_date === dateStr);
                renderList(dayTasks, 'modal-task-list');
            }
        }

        async function clearCompleted() {
            await fetch('/api/todos/clear', { method: 'POST' });
            fetchTodos();
        }

        fetchTodos();
    </script>
</body>
</html>
`

func openBrowser(url string) {
	var err error
	switch runtime.GOOS {
	case "linux":
		err = exec.Command("xdg-open", url).Start()
	case "windows":
		err = exec.Command("roundll32", "url.dll,FileProtocolHandler", url).Start()
	case "darwin":
		err = exec.Command("open", url).Start()
	}
	if err != nil {
		log.Printf("Could not automatically open browser: %v", err)
	}
}

func main() {
	store, err := NewTodoStore("todos.json")
	if err != nil {
		log.Fatalf("Failed to initialize store: %v", err)
	}

	tmpl := template.Must(template.New("index").Parse(htmlTemplate))

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		tmpl.Execute(w, nil)
	})

	http.HandleFunc("/api/todos", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet {
			json.NewEncoder(w).Encode(store.GetAll())
		} else if r.Method == http.MethodPost {
			var body struct {
				Title      string     `json:"title"`
				Priority   Priority   `json:"priority"`
				RepeatType RepeatType `json:"repeat_type"`
				RepeatDays []int      `json:"repeat_days"`
				DueDate    string     `json:"due_date"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err == nil && body.Title != "" {
				item := store.Add(body.Title, body.Priority, body.RepeatType, body.RepeatDays, body.DueDate)
				w.WriteHeader(http.StatusCreated)
				json.NewEncoder(w).Encode(item)
			} else {
				w.WriteHeader(http.StatusBadRequest)
			}
		}
	})

	http.HandleFunc("/api/todos/save-today", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			var todayTasks []TodoItem
			if err := json.NewDecoder(r.Body).Decode(&todayTasks); err == nil {
				savedFile, err := store.SaveTodayStatus(todayTasks)
				if err == nil {
					w.Header().Set("Content-Type", "application/json")
					json.NewEncoder(w).Encode(map[string]string{"status": "success", "file": savedFile})
					return
				}
			}
		}
		w.WriteHeader(http.StatusBadRequest)
	})

	http.HandleFunc("/api/exports/open", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			_ = os.MkdirAll("exports", 0755)
			absPath, err := filepath.Abs("exports")
			if err != nil {
				absPath = "exports"
			}
			openBrowser(absPath)
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusBadRequest)
	})

	http.HandleFunc("/api/todos/toggle", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			idStr := r.URL.Query().Get("id")
			id, err := strconv.Atoi(idStr)
			if err == nil && store.Toggle(id) {
				w.WriteHeader(http.StatusOK)
				return
			}
		}
		w.WriteHeader(http.StatusBadRequest)
	})

	http.HandleFunc("/api/todos/delete", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			idStr := r.URL.Query().Get("id")
			id, err := strconv.Atoi(idStr)
			if err == nil && store.Delete(id) {
				w.WriteHeader(http.StatusOK)
				return
			}
		}
		w.WriteHeader(http.StatusBadRequest)
	})

	http.HandleFunc("/api/todos/clear", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			store.ClearCompleted()
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusBadRequest)
	})

	port := 8080
	url := fmt.Sprintf("http://localhost:%d", port)

	listener, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
	if err != nil {
		fmt.Println("Server is already running. Opening app in browser...")
		openBrowser(url)
		os.Exit(0)
	}

	fmt.Printf("Starting lightweight GUI Todo App at %s ...\n", url)

	go func() {
		time.Sleep(500 * time.Millisecond)
		openBrowser(url)
	}()

	if err := http.Serve(listener, nil); err != nil {
		log.Fatalf("Server failed: %v", err)
	}
}
