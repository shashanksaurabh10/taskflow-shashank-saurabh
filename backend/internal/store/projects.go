package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var ErrNotFound = errors.New("not found")

func (s *Store) CreateProject(ctx context.Context, ownerID uuid.UUID, name string, description *string) (Project, error) {
	id := uuid.New()
	const q = `
		INSERT INTO projects (id, name, description, owner_id)
		VALUES ($1, $2, $3, $4)
		RETURNING id, name, description, owner_id, created_at`
	var p Project
	var desc *string
	err := s.pool.QueryRow(ctx, q, id, name, description, ownerID).Scan(
		&p.ID, &p.Name, &desc, &p.OwnerID, &p.CreatedAt,
	)
	if err != nil {
		return Project{}, err
	}
	p.Description = desc
	return p, nil
}

// UserHasProjectAccess is true if user owns the project or has a task (assignee or creator) in it.
func (s *Store) UserHasProjectAccess(ctx context.Context, userID, projectID uuid.UUID) (bool, error) {
	const q = `
		SELECT EXISTS (
			SELECT 1 FROM projects p
			WHERE p.id = $1 AND p.owner_id = $2
			UNION ALL
			SELECT 1 FROM tasks t
			WHERE t.project_id = $1 AND (t.assignee_id = $2 OR t.creator_id = $2)
			LIMIT 1
		)`
	var ok bool
	err := s.pool.QueryRow(ctx, q, projectID, userID).Scan(&ok)
	return ok, err
}

func (s *Store) UserOwnsProject(ctx context.Context, userID, projectID uuid.UUID) (bool, error) {
	const q = `SELECT EXISTS (SELECT 1 FROM projects WHERE id = $1 AND owner_id = $2)`
	var ok bool
	err := s.pool.QueryRow(ctx, q, projectID, userID).Scan(&ok)
	return ok, err
}

func (s *Store) ListProjects(ctx context.Context, userID uuid.UUID, page, limit, offset int) ([]Project, int, error) {
	const countQ = `
		SELECT COUNT(DISTINCT p.id) FROM projects p
		LEFT JOIN tasks t ON t.project_id = p.id
		WHERE p.owner_id = $1
		   OR t.assignee_id = $1
		   OR t.creator_id = $1`
	var total int
	if err := s.pool.QueryRow(ctx, countQ, userID).Scan(&total); err != nil {
		return nil, 0, err
	}

	const q = `
		SELECT DISTINCT p.id, p.name, p.description, p.owner_id, p.created_at
		FROM projects p
		LEFT JOIN tasks t ON t.project_id = p.id
		WHERE p.owner_id = $1
		   OR t.assignee_id = $1
		   OR t.creator_id = $1
		ORDER BY p.created_at DESC
		LIMIT $2 OFFSET $3`
	rows, err := s.pool.Query(ctx, q, userID, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]Project, 0)
	for rows.Next() {
		var p Project
		var desc *string
		if err := rows.Scan(&p.ID, &p.Name, &desc, &p.OwnerID, &p.CreatedAt); err != nil {
			return nil, 0, err
		}
		p.Description = desc
		out = append(out, p)
	}
	return out, total, rows.Err()
}

func (s *Store) GetProjectByID(ctx context.Context, projectID uuid.UUID) (Project, error) {
	const q = `SELECT id, name, description, owner_id, created_at FROM projects WHERE id = $1`
	var p Project
	var desc *string
	err := s.pool.QueryRow(ctx, q, projectID).Scan(&p.ID, &p.Name, &desc, &p.OwnerID, &p.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Project{}, ErrNotFound
	}
	p.Description = desc
	return p, err
}

func (s *Store) ListTasksForProject(ctx context.Context, projectID uuid.UUID, status *string, assignee *uuid.UUID, limit, offset int) ([]Task, int, error) {
	args := []any{projectID}
	var filters []string
	filters = append(filters, "t.project_id = $1")
	argPos := 2
	if status != nil && *status != "" {
		filters = append(filters, fmt.Sprintf("t.status = $%d::task_status", argPos))
		args = append(args, *status)
		argPos++
	}
	if assignee != nil {
		filters = append(filters, fmt.Sprintf("t.assignee_id = $%d", argPos))
		args = append(args, *assignee)
		argPos++
	}
	where := strings.Join(filters, " AND ")

	countQ := fmt.Sprintf(`SELECT COUNT(*) FROM tasks t WHERE %s`, where)
	var total int
	if err := s.pool.QueryRow(ctx, countQ, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	q := fmt.Sprintf(`
		SELECT t.id, t.title, t.description, t.status::text, t.priority::text, t.project_id,
		       t.assignee_id, t.creator_id, t.due_date, t.created_at, t.updated_at
		FROM tasks t
		WHERE %s
		ORDER BY t.created_at DESC
		LIMIT $%d OFFSET $%d`, where, argPos, argPos+1)
	args = append(args, limit, offset)
	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	tasks, err := scanTasks(rows)
	return tasks, total, err
}

func (s *Store) ListAllTasksForProject(ctx context.Context, projectID uuid.UUID) ([]Task, error) {
	const q = `
		SELECT t.id, t.title, t.description, t.status::text, t.priority::text, t.project_id,
		       t.assignee_id, t.creator_id, t.due_date, t.created_at, t.updated_at
		FROM tasks t
		WHERE t.project_id = $1
		ORDER BY t.created_at DESC`
	rows, err := s.pool.Query(ctx, q, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanTasks(rows)
}

func scanTasks(rows pgx.Rows) ([]Task, error) {
	out := make([]Task, 0)
	for rows.Next() {
		var t Task
		var status, prio string
		var desc *string
		var due *time.Time
		if err := rows.Scan(
			&t.ID, &t.Title, &desc, &status, &prio, &t.ProjectID,
			&t.AssigneeID, &t.CreatorID, &due, &t.CreatedAt, &t.UpdatedAt,
		); err != nil {
			return nil, err
		}
		t.Description = desc
		t.Status = TaskStatus(status)
		t.Priority = TaskPriority(prio)
		if due != nil {
			ds := due.UTC().Format("2006-01-02")
			t.DueDate = &ds
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) UpdateProject(ctx context.Context, projectID uuid.UUID, name *string, description *string) (Project, error) {
	// fetch current
	p, err := s.GetProjectByID(ctx, projectID)
	if err != nil {
		return Project{}, err
	}
	newName := p.Name
	if name != nil {
		newName = *name
	}
	var newDesc *string
	if description != nil {
		newDesc = description
	} else {
		newDesc = p.Description
	}
	const q = `
		UPDATE projects SET name = $2, description = $3
		WHERE id = $1
		RETURNING id, name, description, owner_id, created_at`
	var out Project
	var desc *string
	err = s.pool.QueryRow(ctx, q, projectID, newName, newDesc).Scan(
		&out.ID, &out.Name, &desc, &out.OwnerID, &out.CreatedAt,
	)
	out.Description = desc
	return out, err
}

func (s *Store) DeleteProject(ctx context.Context, projectID uuid.UUID) error {
	cmd, err := s.pool.Exec(ctx, `DELETE FROM projects WHERE id = $1`, projectID)
	if err != nil {
		return err
	}
	if cmd.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) ProjectStats(ctx context.Context, projectID uuid.UUID) (map[string]int, map[string]map[string]int, error) {
	byStatus := map[string]int{"todo": 0, "in_progress": 0, "done": 0}
	const q1 = `SELECT status::text, COUNT(*) FROM tasks WHERE project_id = $1 GROUP BY status`
	rows, err := s.pool.Query(ctx, q1, projectID)
	if err != nil {
		return nil, nil, err
	}
	for rows.Next() {
		var st string
		var n int
		if err := rows.Scan(&st, &n); err != nil {
			rows.Close()
			return nil, nil, err
		}
		byStatus[st] = n
	}
	rows.Close()

	byAssignee := map[string]map[string]int{}
	const q2 = `
		SELECT COALESCE(assignee_id::text, 'unassigned'), status::text, COUNT(*)
		FROM tasks WHERE project_id = $1
		GROUP BY assignee_id, status`
	rows2, err := s.pool.Query(ctx, q2, projectID)
	if err != nil {
		return nil, nil, err
	}
	defer rows2.Close()
	for rows2.Next() {
		var aid, st string
		var n int
		if err := rows2.Scan(&aid, &st, &n); err != nil {
			return nil, nil, err
		}
		if byAssignee[aid] == nil {
			byAssignee[aid] = map[string]int{"todo": 0, "in_progress": 0, "done": 0}
		}
		byAssignee[aid][st] = n
	}
	return byStatus, byAssignee, rows2.Err()
}
