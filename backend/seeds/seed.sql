-- Same data as migration `000002_seed` (for reference / manual replay only).
-- Normal startup applies seeds via golang-migrate.

INSERT INTO users (id, name, email, password, created_at)
VALUES (
    '11111111-1111-1111-1111-111111111101'::uuid,
    'Test User',
    'test@example.com',
    '$2a$12$lf6GlATgSrH7HCO08CLXXel18ld7bK/It8I54JwfQL7vxRkI4CooC',
    TIMESTAMPTZ '2026-04-01 10:00:00+00'
);

INSERT INTO projects (id, name, description, owner_id, created_at)
VALUES (
    '22222222-2222-2222-2222-222222222201'::uuid,
    'Sample Project',
    'Seeded project for reviewers',
    '11111111-1111-1111-1111-111111111101'::uuid,
    TIMESTAMPTZ '2026-04-01 10:05:00+00'
);

INSERT INTO tasks (id, title, description, status, priority, project_id, assignee_id, creator_id, due_date, created_at, updated_at)
VALUES
    (
        '33333333-3333-3333-3333-333333333301'::uuid,
        'Draft project plan',
        'Outline milestones',
        'todo',
        'low',
        '22222222-2222-2222-2222-222222222201'::uuid,
        NULL,
        '11111111-1111-1111-1111-111111111101'::uuid,
        DATE '2026-05-01',
        TIMESTAMPTZ '2026-04-02 09:00:00+00',
        TIMESTAMPTZ '2026-04-02 09:00:00+00'
    ),
    (
        '33333333-3333-3333-3333-333333333302'::uuid,
        'Implement API',
        'REST handlers and auth',
        'in_progress',
        'high',
        '22222222-2222-2222-2222-222222222201'::uuid,
        '11111111-1111-1111-1111-111111111101'::uuid,
        '11111111-1111-1111-1111-111111111101'::uuid,
        DATE '2026-04-15',
        TIMESTAMPTZ '2026-04-03 11:00:00+00',
        TIMESTAMPTZ '2026-04-03 11:00:00+00'
    ),
    (
        '33333333-3333-3333-3333-333333333303'::uuid,
        'Write README',
        'Architecture and setup',
        'done',
        'medium',
        '22222222-2222-2222-2222-222222222201'::uuid,
        '11111111-1111-1111-1111-111111111101'::uuid,
        '11111111-1111-1111-1111-111111111101'::uuid,
        DATE '2026-04-10',
        TIMESTAMPTZ '2026-04-04 14:00:00+00',
        TIMESTAMPTZ '2026-04-05 08:00:00+00'
    );
