DROP TABLE IF EXISTS teacher_grade_details;
DROP TABLE IF EXISTS teacher_grades;

ALTER TABLE grades
DROP COLUMN IF EXISTS is_locked,
DROP COLUMN IF EXISTS is_complete;
