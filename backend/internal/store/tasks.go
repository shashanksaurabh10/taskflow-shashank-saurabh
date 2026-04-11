package store

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (s *Store) CreateTask(ctx context.Context, projectID, creatorID uuid.UUID, title string, description *string, priority TaskPriority, assigneeID *uuid.UUID, dueDate *string) (Task, error) {
	id := uuid.New()
	var due *time.Time
	if dueDate != nil && *dueDate != "" {
		t, err := time.Parse("2006-01-02", *dueDate)
		if err != nil {
			return Task{}, err
		}
		due = &t
	}
	if priority == "" {
		priority = PriorityMedium
	}
	const q = `
		INSERT INTO tasks (id, title, description, status, priority, project_id, assignee_id, creator_id, due_date)
		VALUES ($1, $2, $3, 'todo', $4::task_priority, $5, $6, $7, $8)
		RETURNING id, title, description, status::text, priority::text, project_id, assignee_id, creator_id, due_date, created_at, updated_at`
	var t Task
	var st, pr string
	var desc *string
	var dueOut *time.Time
	err := s.pool.QueryRow(ctx, q, id, title, description, string(priority), projectID, assigneeID, creatorID, due).Scan(
		&t.ID, &t.Title, &desc, &st, &pr, &t.ProjectID, &t.AssigneeID, &t.CreatorID, &dueOut, &t.CreatedAt, &t.UpdatedAt,
	)
	if err != nil {
		return Task{}, err
	}
	t.Description = desc
	t.Status = TaskStatus(st)
	t.Priority = TaskPriority(pr)
	if dueOut != nil {
		ds := dueOut.UTC().Format("2006-01-02")
		t.DueDate = &ds
	}
	return t, nil
}

func (s *Store) GetTaskByID(ctx context.Context, taskID uuid.UUID) (Task, error) {
	const q = `
		SELECT id, title, description, status::text, priority::text, project_id, assignee_id, creator_id, due_date, created_at, updated_at
		FROM tasks WHERE id = $1`
	var t Task
	var st, pr string
	var desc *string
	var due *time.Time
	err := s.pool.QueryRow(ctx, q, taskID).Scan(
		&t.ID, &t.Title, &desc, &st, &pr, &t.ProjectID, &t.AssigneeID, &t.CreatorID, &due, &t.CreatedAt, &t.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Task{}, ErrNotFound
	}
	if err != nil {
		return Task{}, err
	}
	t.Description = desc
	t.Status = TaskStatus(st)
	t.Priority = TaskPriority(pr)
	if due != nil {
		ds := due.UTC().Format("2006-01-02")
		t.DueDate = &ds
	}
	return t, nil
}

func (s *Store) UpdateTask(ctx context.Context, taskID uuid.UUID, title, description *string, status *TaskStatus, priority *TaskPriority, assigneeSet bool, assigneeID *uuid.UUID, dueDate *string) (Task, error) {
	cur, err := s.GetTaskByID(ctx, taskID)
	if err != nil {
		return Task{}, err
	}
	newTitle := cur.Title
	if title != nil {
		newTitle = *title
	}
	newDesc := cur.Description
	if description != nil {
		newDesc = description
	}
	newStatus := cur.Status
	if status != nil {
		newStatus = *status
	}
	newPrio := cur.Priority
	if priority != nil {
		newPrio = *priority
	}
	newAssignee := cur.AssigneeID
	if assigneeSet {
		newAssignee = assigneeID
	}
	var newDue *time.Time
	if dueDate != nil {
		if *dueDate == "" {
			newDue = nil
		} else {
			t, err := time.Parse("2006-01-02", *dueDate)
			if err != nil {
				return Task{}, err
			}
			newDue = &t
		}
	} else {
		if cur.DueDate != nil {
			t, _ := time.Parse("2006-01-02", *cur.DueDate)
			newDue = &t
		}
	}

	const q = `
		UPDATE tasks SET
			title = $2,
			description = $3,
			status = $4::task_status,
			priority = $5::task_priority,
			assignee_id = $6,
			due_date = $7,
			updated_at = NOW()
		WHERE id = $1
		RETURNING id, title, description, status::text, priority::text, project_id, assignee_id, creator_id, due_date, created_at, updated_at`
	var t Task
	var st, pr string
	var desc *string
	var dueOut *time.Time
	err = s.pool.QueryRow(ctx, q, taskID, newTitle, newDesc, string(newStatus), string(newPrio), newAssignee, newDue).Scan(
		&t.ID, &t.Title, &desc, &st, &pr, &t.ProjectID, &t.AssigneeID, &t.CreatorID, &dueOut, &t.CreatedAt, &t.UpdatedAt,
	)
	if err != nil {
		return Task{}, err
	}
	t.Description = desc
	t.Status = TaskStatus(st)
	t.Priority = TaskPriority(pr)
	if dueOut != nil {
		ds := dueOut.UTC().Format("2006-01-02")
		t.DueDate = &ds
	}
	return t, nil
}

func (s *Store) DeleteTask(ctx context.Context, taskID uuid.UUID) error {
	cmd, err := s.pool.Exec(ctx, `DELETE FROM tasks WHERE id = $1`, taskID)
	if err != nil {
		return err
	}
	if cmd.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
