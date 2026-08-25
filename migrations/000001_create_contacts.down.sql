-- Down migrations are kept only as documentation. The runner is forward-only:
-- production schema changes (and this course's expand/contract migration) are
-- built on never rolling back.
DROP TABLE contacts;
