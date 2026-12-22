DROP TABLE idempotency, notification, artifact, work_note, event, resource_lock, claim, task_link, task, task_group,
    agent_token, agent, member, project, user_session, user_identity, app_user, workspace;
DROP FUNCTION event_is_append_only();
DROP FUNCTION current_projects();
