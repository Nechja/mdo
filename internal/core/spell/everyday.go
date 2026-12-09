package spell

import "strings"

const everydayStem = "everyday"

var everydayWords = strings.Join(strings.Fields(`
ok todo todos repo repos config configs backend backends frontend frontends async
standup standups signup signups checkbox checkboxes dropdown dropdowns dev devs
url urls pdf pdfs wifi fyi btw asap tbd lol hmm github meetup meetups
changelog changelogs codebase codebases onboarding offboarding dataset datasets
webhook webhooks auth api apis json yaml html css sql cli ui ux
timebox timeboxed retro retros roadmap roadmaps okr okrs kpi kpis
journaling subtask subtasks wikilink wikilinks backlink backlinks frontmatter
ebook ebooks livestream livestreams vlog vlogs dm dms npm env envs localhost
hotfix hotfixes refactor refactors refactoring refactored linter linters
rollout rollouts uptime runbook runbooks cron
attendee attendees invitee invitees stakeholder stakeholders deliverable deliverables
offsite offsites onsite breakout breakouts timesheet timesheets payslip payslips
workstream workstreams headcount learnings onboard offboard bcc whiteboard whiteboards
subteam subteams
qty qtys amt amts avg misc approx dept depts est
`), "\n")
