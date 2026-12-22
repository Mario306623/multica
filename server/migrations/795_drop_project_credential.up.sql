-- Project-scoped credentials are gone: a project now names a workspace Jenkins
-- connection and the job to build (project_jenkins_binding), and the credential
-- lives in that connection. Dropping the table removes the stored values with
-- it.
DROP TABLE IF EXISTS project_credential;
