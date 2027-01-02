# Changelog
All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]
### Added
- Identify distinct crash samples by SHA-256 and track independently saved originals across supported renames and restarts.
- Persist completed analysis results to avoid repeating successful execution after interrupted delivery.
- Collect and verify crashes automatically without an open browser, sharing a durable queue with manual actions.
- Group verified samples within each job by complete, trimmed, case-sensitive BugID.
- Select the smallest representative and provide group downloads containing one entry per distinct SHA-256.

### Changed
- Serialize agent analysis with cancellation and execution deadlines.
- Use one compact list with distinct-sample/occurrence badges and the agreed action icons.
- Combine description and impact, remove duplicate details and sample paths from cards, and add SHA-256 copying.
- Keep failed verification on Unverified cards with the latest error and a manual retry action.

### Fixed
- Keep group download errors on the Crashes page using the existing download alerts.
- Preserve module and function details on labeled crash cards without duplicating header information.
- Restore filtering for crashes with no recorded function while preserving literal function names in existing URLs.
- Show job names and IDs in crash filters, including unavailable-job context.
- Disable all crash-card actions after successful deletion until the page reloads.
- Restore expanded-card borders and risk text colors on grouped crash cards.
- Restore the Crashes search and Expand all toolbar, inline filter labels and responsive filter controls while retaining catalog-wide filtering.
- Display crash empty states across the content width and distinguish an empty catalog from filters with no matches.
- Apply crash searches and filters explicitly so delayed searches cannot discard newer input or override page navigation.
- Display conflicting analysis as Not assessed consistently with risk filtering.

## [2.3.0] - 2026-12-25
### Added
- Icons to navigation links and an icon-only menu button.
- Fit charts, legends and value tables to the available width.
- Colors to job statistics action icons.
- Add dark mode colors for shared interface elements.
- Allow switching between System, Dark and Light and remember the selected appearance.

### Changed
- Store plots under the configured data directory.
- Open a compact, right-aligned navigation menu on smaller screens.
- Adjust the sign-in form for narrow screens and landscape displays.
- Keep Search and Expand all together on the Agents, Jobs and Crashes pages.
- Group agent actions on the right of each card using compact, color-coded icons.
- Show Status, Job, Risk and Function as four visible dropdowns on the Crashes page.
- Show available crash actions directly on each card as color-coded icons.
- Replace the Jobs status buttons with a single selector showing counts for the current page.
- Match the Agent selector to Status and stack both below Search and Expand all on phones.
- Show equal-sized status marks on folded job cards and numbered tiles on expanded cards.
- Replace the More menu on job cards with right-aligned icons for available actions.
- Use one Show definitions switch that starts off and keeps its setting when switching instances.
- Arrange the Job overview in two columns on phones and use icon-only actions at all widths.
- Keep the instance selector and Refresh plot data icon together on small screens.
- Place actions beside the title on Agents, Jobs and Crashes and reduce top spacing on phones.
- Give Search and filters more room by removing the surrounding panel on phones.
- Reorder filters on wider screens and keep Search and Expand all together with 44 px controls.
- Show counts in badges beside All, Enabled and Disabled on Agents.
- Shorten visible crash status options while keeping counts in accessible labels and tooltips.
- Clarify Status and Agent labels, use singular and plural job counts and enlarge choices on phones.
- Use down and up chevrons, orange borders on open cards, white action rows and consistent status colors.
- Shorten the Plots heading and the instance count label in Job view.
- Improve light-mode contrast for text, alerts, controls, status indicators and charts.
- Show elapsed time since the last statistics update and keep the exact UTC timestamp in a tooltip.
- Center numbered instance buttons in rows of up to ten on expanded job cards.
- Use the same machine icon on Job and Agent cards.
- Open Edit configuration directly for confirmed idle and editable jobs.
- Arrange related configuration values together to reduce scrolling in the summary dialog.
- Reduce the width of Delete all crashes while retaining its height.
- Adapt cards, filters and status indicators to dark mode.
- Adapt forms, validation messages and file controls to dark mode.
- Adapt job statistics and plots to dark mode.

### Fixed
- Report database file access errors at startup instead of panicking.
- Keep sticky form actions and the footer clear of the phone's bottom safe area.
- Keep the Plots breadcrumb linked to the selected instance while the job name loads or is unavailable.
- Keep the focused confirmation checkbox and its label above the sticky action bar on Upload inputs.
- Return keyboard focus to Status or Search when a status update hides the focused job.
- Add spacing between upload feedback and the input panel.

### Removed
- New agent, Edit agent, About export files, How alerts work, Signed in and Job summary sidebars.
- Summary from Edit crash and restore the previous list context when returning to Crashes.
- Keep the selected instance's statistics expanded and remove the collapse arrow from Job view.
- Duplicate Back to run link from Plots. Use the job name in the breadcrumb to return to Job view.
- Simplified section links on New job and Edit job while keeping active and keyboard focus indicators.
- Avoid repeated warnings while instances are waiting for statistics.

## [2.2.0] - 2026-12-13
### Added
- Onboarding guidance and refresh account pages.
- Selected file names and sizes on import and seed-upload forms.
- Keyboard navigation and a single tab stop to the fuzzer instance selector.
- Plot refresh controls and display refresh status and failures.
- Filtering by recorded function name to the crashes page.
- Setup guidance and saved connection context to agent forms.
- Responsive section sidebar to job configuration forms.
- Clear filters actions and page-specific no-match messages to agent, job and crash lists.
- Show how many cards match on the current page and offer clear filters beside the count.
- Read-only saved configuration dialog to job cards.
- Confirmation dialogs before deleting agents, jobs, crash records or all crashes.
- Recovery guidance for missing job statistics and plot images, and per-image load failure messages.
- Validation summary with links to invalid fields on the job create and edit forms.
- File drop areas on the import and input-upload forms.
- Render instance plot data as SVG charts with legends and values tables, retaining generated image fallback.
- Warning about empty, oversized or wrongly typed files in the import and input-upload file summaries.
- Accessible names for configuration and upload forms.
- Icons to new agent, new job, and import jobs actions.
- Risk bars to crash cards, details, editing and previews.
- Onboarding step numbers to HTML and accessible headings.
- Add icons to saved connection check and crash actions.
- Show when agent connection checks completed.
- Recovery links to unavailable edit pages.
- Observed job and instance status in the configuration dialog.
- Description label on expanded crash cards.
- Server icon beside agent addresses.
- Show the signed-in username in the desktop account menu.
- Explain why input upload is unavailable.
- Show the requested path and recovery links on browser 404 pages.
- Paginate the jobs list so every saved job is reachable.
- Show when job run state is unconfirmed and when statistics were last updated.

### Changed
- Upgrade to Bootstrap 6.0.0-alpha.1 and jQuery 4.0.0.
- Label the mobile and tablet menu and support closing it with Escape.
- Add visibility icons to the agent secret key controls.
- Show verification on the crash edit page and offer reports only when analysis is available.
- Redesign shared layouts and styles for Bootstrap 6 and jQuery 4.
- Redesign navigation and shared card-list controls.
- Redesign configuration forms and add section navigation.
- Redesign job cards and add status summaries and filters.
- Distinguish partial startup from failed instances in job summaries and filters.
- Redesign instance statistics and plot layouts.
- Redesign agent and crash cards and add list filters.
- Improve import, seed-upload and crash-edit guidance and context.
- Use full-width panels for job import and seed uploads.
- Merge card expand and collapse actions into one button beside the list filters.
- Refine the home onboarding layout and add a preparation checklist.
- Replace navigation menus with direct links, add account menu and skip-to-content link.
- Group settings into SMTP server and sender sections and add a validation summary.
- Move search from the navigation bar into the agent, job and crash list toolbars.
- Group crash-edit fields into Analysis, Source and Notes sections with field-specific guidance.
- Show job statistics as one divided panel per instance.
- Refine crash details, instance statistics, plot and form navigation, and sign-in feedback.
- Regroup job configuration sections and refine shared card controls, descriptions and switches.
- Refine onboarding, file selection and upload context, instance statistics and crash/profile editing feedback.
- Inline agent connection results and improve configuration summaries, dialog navigation, form context and action icon colors.
- Unify page headings and empty states, improve list action placement, and clarify required, optional and technical fields.
- Show per-page counts on agent, job and crash status filters and add a crash verification summary.
- Align shared body and form typography and link colours with the interface design, and dock form actions in a sticky panel.
- Unify list filters, search and folding in one responsive toolbar using shared HTML templates.
- Check saved agent connections inline without disabling sibling actions or losing unsaved edits.
- Show saved agent names and email alert state, and confirm input replacement before uploading.
- Explain crash risk access types in card details and show saved agent context when editing crashes.
- Name the crash in each crash card action for screen readers and label unanalyzed crash cards as Unverified crash or Analysis unavailable.
- Connect job and settings help text to its fields and clarify banner, CPU core, target offset and BugId directory help.
- Move statistics, form feedback, and plot controls into HTML templates.
- Clarify agent and job names in page context, choices and actions.
- Preserve fid statistics selection across refreshes and plot links.
- Align crash filter order and risk labels, clarify search and page scope.
- Respect reduced motion in fold icons, home shortcuts and alerts.
- Improve list card identities, metadata and search guidance.
- Refine job statistics layout and heading structure.
- Use level-two headings for agent, job, and crash card titles.
- Show IDs for unnamed crash jobs and agents, attribute impact to BugId.
- Clarify saved agent details and secret key guidance.
- Align empty agent and job list action labels and icons.
- Align card ID and status colours.
- Refine card and instance status indicators.
- Name the sign-in form and remove redundant placeholders.
- Give unknown job instance panels dashed borders and red progress text.
- Label agent and job creation pages consistently.
- Improve input-upload context with ID fallbacks, tooltips and wrapping.
- Clarify the empty crash state and Open Jobs link.
- Clarify the job import page and export file format.
- Show up to 50 crashes per page, with pagination below the cards.
- Standardize the Agents, Jobs, and Crashes list toolbars.
- Clarify job status and crash verification guidance.
- Clarify SMTP settings and the alert interval.
- Improve plot controls and support longer runs.
- Refine job and crash action menus and buttons.
- Add numbered sections to both job forms.
- Simplify the profile summary and actions.
- Use consistent title for the account menu, page title and heading.
- Align agent card actions, show assigned job totals, and place agent and job IDs before titles.
- Show confirmed state on job run and edit pages and time out run statistics and plot requests.

### Fixed
- Prefill profile fields, so saving no longer clears the alert email, and explain password requirements.
- Submit the port from the agent edit form so saving keeps the configured port.
- Number fuzzer instance selector tiles by instance ID so sparse or non-sequential statistics are no longer mislabeled.
- Keep the selected instance when retrying a statistics request and warn when another instance is shown instead.
- Keep the initially displayed instance selected when statistics arrive for other instances.
- Match numeric job field hints to the other form hints.
- Keep plot controls full width and touch friendly across mobile sizes.
- Keep one set of plot actions and shorten the final breadcrumb to plots.
- Place action bars below the short form panels.
- Keep a delayed plot response from overriding a newer instance selection.
- Align tablet form sections and job section navigation with the draft.
- Keep the mobile header visible and open its menu over the page.
- Keep job run statistics in two columns at intermediate widths.
- Wrap long target and instrumentation values in the job run overview on touch devices.
- Default new agents to enabled, save the selected state, and validate both agent forms.
- Distinguish empty plots from refresh errors and report success only after all charts are generated.
- Skip automatic plot reloads after unsuccessful refreshes and keep visible charts marked as stale.
- Keep card menus visible, hide unavailable job actions and separate alerts from list toolbars.
- Let the entire saved job configuration dialog scroll on short screens so its actions stay reachable.
- Keep job and crash lists usable when related records are missing.
- Keep the upload seeds page usable and explain why uploads are blocked when the assigned agent is missing.
- Resolve instance IDs correctly for banners ending in digits.
- Keep job edit inputs when a state change blocks saving.
- Require an explicit replacement when editing a job whose assigned agent is missing.
- Guide users to register an agent before creating a job and offer a retry if loading agents fails.
- Save BugID and fuzzer ID changes from crash edit.
- Report the observed state when checking the selected instance.
- Show instance states on touch devices and label available restart actions on job cards.
- Prevent expanded cards from overlapping and hiding controls after filtering or status updates.
- Show job state as unconfirmed when the active instance count differs from the saved configuration.
- Preserve crash records when verification fails.
- Show new action feedback after an alert is dismissed.
- Distinguish sign-in failures from action and connection errors.
- Bound crash requests and explain when an agent is unavailable.
- Resume scheduled crash checks when the agent reconnects.
- End alert monitoring when all instances have stopped or failed and no start is pending.
- Prevent cards from stacking in a single column when a filter hides the first card.
- Prevent neighboring cards from covering controls during expansion on touch devices.

## [2.1.0] - 2026-09-12
### Added
- Settings page for SMTP and the email alert interval.

## [2.0.0] - 2026-09-09
### Added
- Crash downloads, HTML reports and a separate job Export action.

## [1.2.0] - 2026-09-08
### Added
- Seed uploads for idle jobs, with file replacement.

## [1.1.0] - 2026-09-07
### Changed
- Compact live job indicators, contextual actions and improved navigation.

## [1.0.0] - 2026-09-06
### Fixed
- Reliable job startup, retries, cancellation, shutdown and restart tracking.

## [0.8.0] - 2026-04-09
### Added
- Support for PageHeap‑enabled .ph harness during crash verification.
- Support for AFL postprocessor library.

### Changed
- Use the label "unavailable" for false positives.
- Make job startup to be async with per-instance status tracking.
- Update Docker base images to Go v1.26.1 and Alpine v3.23.

### Fixed
- Zombie child processes during crash verification using Windows job objects.
- Crash auto-increment counter not resetting after deletion.

## [0.7.0] - 2025-11-30
### Added
- Removal of output directory upon resuming if autoresume is disabled.
- Initial support for TinyInst.
- Active path indicator to navigation.

### Changed
- Copy hashed samples to a unified directory when collecting crashes.
- Use function address as function name until verification.
- Update dependencies.
- Upgrade to Bootstrap 5.
- Migrate card columns to Masonry.

### Fixed
- Agent build command to use correct working directory.

## [0.6.1] - 2025-04-20
### Changed
- Tidied go.mod.
- Update Docker base images.

## [0.6.0] - 2025-04-20
### Added
- Support for custom bug bucket feature.
- Support for 40 parallel fuzzer instances.
- Variable mode to allow for varying parameters.
- Sequential mode to allow execution of numbered target applications.

### Changed
- Infer binary directory from target architecture.
- Default risk set to none.

### Fixed
- Remove usage of deprecated io/ioutil package.

## [0.5.0] - 2022-06-08
### Added
- Ability to export/import jobs.
- Periodic email alerts of new crashes.
- Button to purge crash records from database.

### Changed
- Update Bootstrap icons to v1.8.3.
- Update button style for jobs.
- Update Docker base images.

## [0.4.0] - 2022-02-05
### Changed
- Type of fID changed from string to integer.

## [0.3.1] - 2022-02-02
### Changed
- More specific regex pattern for crash detection.

### Fixed
- Replace invalid execs_per_sec value for unmarshaling.
- Ignore unspecified or zero value for memory limit.

## [0.3.0] - 2021-12-18
### Added
- Support for using WinAFL as a pre-configured tool for DynamoRIO.
- Support for afl-fuzz environment variables and autoresume.

### Changed
- Update fuzzing job templates.

### Fixed
- Purging of crash recrods from the database.
- Handle error when Python path is incorrect.
- Use the randomly generated shared memory name.

## [0.2.0] - 2021-11-02
### Added
- Support for additional afl-fuzz options.

### Fixed
- Minor template issues.
- Check if process was found before killing it.

## [0.1.0] - 2021-10-10
### Added
- Support for sample delivery via shared memory.

### Changed
- Set coverage type values in job creation form.
- Update build constraints.
- Migrate structable from Masterminds to sgabe.

### Fixed
- Increase the width of the search box.
- Overflowing card header.
- Hide pager for single page.

## [0.0.7] - 2021-10-02
### Changed
- Gin version bumped to fix CVE-2020-28483.

## [0.0.6] - 2021-04-10
### Added
- Common template functions provided by Sprig.
- Pagination to navigate through the crashes.
- Search box to filter cards.

## [0.0.5] - 2021-04-01
### Fixed
- Prevent erroneous user profile update.
- jQuery AJAX used to download binary crash samples.

## [0.0.4] - 2021-03-22
### Added
- Flag to enable debug mode and non-secure session cookie.
- Show bitmap coverage information among overall results.

### Fixed
- Show target method when offset is not specified.
- Binding to command line host and port flags.
- Anonymous function as parameter to setTimeout().

### Changed
- Allow running up to 20 fuzzer instances simultaneously.
- Reload the page after successfully starting a job.
- Use goroutine to read process's standard output.
- More specific regex pattern to find crash samples.

## [0.0.3] - 2021-01-24
### Added
- Support additional command line arguments for target application.
- Support for absolute paths for input and output.

### Fixed
- Fix regex pattern used to extract crash location from BugId output.
- Return early on invalid number of PIDs provided for checking a job.
- Missing instrumentation option to set target_offset.

### Changed
- Use smaller font size in footer for mobile screens.
- Allow crash analysis when page heap is not enabled.
- Allow running up to 8 fuzzer instances simultaneously.
- Sort crashes in descending order by internal ID.
- Update crash file paths when resuming aborted jobs.
- Increase request timeout to avoid errors when starting jobs.
- Increase database query limit to display more crashes.
- Refactor crash template.
- Improve regex pattern to detect system errors.

### Removed
- Unused id attributes in the HTML templates.
- Unused CSS stylesheet.

## [0.0.2] - 2020-12-14
### Removed
- Unnecessary debug print.

## [0.0.1] - 2020-12-14
### Added
- Initial commit.

### Changed
- Redirect logged in users to jobs when page was not found.
- Improved template renderer to use layouts.

[Unreleased]: https://github.com/sgabe/winaflpet/compare/v2.3.0...HEAD
[2.3.0]: https://github.com/sgabe/winaflpet/releases/tag/v2.3.0
[2.2.0]: https://github.com/sgabe/winaflpet/releases/tag/v2.2.0
[2.1.0]: https://github.com/sgabe/winaflpet/releases/tag/v2.1.0
[2.0.0]: https://github.com/sgabe/winaflpet/releases/tag/v2.0.0
[1.2.0]: https://github.com/sgabe/winaflpet/releases/tag/v1.2.0
[1.1.0]: https://github.com/sgabe/winaflpet/releases/tag/v1.1.0
[1.0.0]: https://github.com/sgabe/winaflpet/releases/tag/v1.0.0
[0.8.0]: https://github.com/sgabe/winaflpet/releases/tag/v0.8.0
[0.7.0]: https://github.com/sgabe/winaflpet/releases/tag/v0.7.0
[0.6.1]: https://github.com/sgabe/winaflpet/releases/tag/v0.6.1
[0.6.0]: https://github.com/sgabe/winaflpet/releases/tag/v0.6.0
[0.5.0]: https://github.com/sgabe/winaflpet/releases/tag/v0.5.0
[0.4.0]: https://github.com/sgabe/winaflpet/releases/tag/v0.4.0
[0.3.1]: https://github.com/sgabe/winaflpet/releases/tag/v0.3.1
[0.3.0]: https://github.com/sgabe/winaflpet/releases/tag/v0.3.0
[0.2.0]: https://github.com/sgabe/winaflpet/releases/tag/v0.2.0
[0.1.0]: https://github.com/sgabe/winaflpet/releases/tag/v0.1.0
[0.0.7]: https://github.com/sgabe/winaflpet/releases/tag/v0.0.7
[0.0.6]: https://github.com/sgabe/winaflpet/releases/tag/v0.0.6
[0.0.5]: https://github.com/sgabe/winaflpet/releases/tag/v0.0.5
[0.0.4]: https://github.com/sgabe/winaflpet/releases/tag/v0.0.4
[0.0.3]: https://github.com/sgabe/winaflpet/releases/tag/v0.0.3
[0.0.2]: https://github.com/sgabe/winaflpet/releases/tag/v0.0.2
[0.0.1]: https://github.com/sgabe/winaflpet/releases/tag/v0.0.1