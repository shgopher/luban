CREATE TABLE action_item (
    id        serial PRIMARY KEY,
    incident  text    NOT NULL,
    action    text    NOT NULL CHECK (
        action NOT LIKE '%加强%' AND action NOT LIKE '%注意%'
        AND action NOT LIKE '%提高意识%' AND action NOT LIKE '%重视%'
        AND action NOT LIKE '%小心%'
    ),
    owner     text    NOT NULL CHECK (length(btrim(owner)) > 0),
    due_date  date    NOT NULL,
    verify    text    NOT NULL CHECK (length(btrim(verify)) > 0),
    kind      text    NOT NULL CHECK (kind IN ('prevent', 'detect', 'mitigate', 'process')),
    closed    boolean NOT NULL DEFAULT false
);

CREATE VIEW overdue_action AS
SELECT incident, action, owner, due_date, verify
FROM action_item
WHERE NOT closed AND due_date < CURRENT_DATE;