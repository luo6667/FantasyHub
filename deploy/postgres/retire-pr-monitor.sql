BEGIN;

DROP TABLE IF EXISTS public.github_prs;

DELETE FROM public.job_runs
WHERE job_type = 'pr.sync';

UPDATE public.weekly_reports
SET metrics = metrics - 'pr_alerts'
    #- '{week_over_week,pr_alerts}'
    #- '{sparklines,pr_alerts}'
WHERE metrics ? 'pr_alerts'
   OR (metrics->'week_over_week') ? 'pr_alerts'
   OR (metrics->'sparklines') ? 'pr_alerts';

COMMIT;
