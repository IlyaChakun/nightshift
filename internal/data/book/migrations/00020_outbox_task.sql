-- +goose Up
-- The doors read a task's chat cards from the outbox (ListTaskChatCards), for every open task
-- on each inbox call. The outbox stays small (one row per message), so a plain index is enough.
CREATE INDEX outbox_task_chat ON book.outbox (task_id, id) WHERE target = 'chat';

