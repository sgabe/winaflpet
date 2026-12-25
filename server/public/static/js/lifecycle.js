$(function () {
    $(".card.job[data-guid]").each(function () {
        var card = $(this), guid = card.attr("data-guid"), busy = false, checking = false;
        var startUnconfirmed = true;
        var progress = card.find(".job-progress"), instances = card.find(".instance-progress");
        var command = $("<div class='job-command-status small' role='status'>").insertAfter(progress);
        var running = card.find(".job-running");
        var summary = card.find(".job-config"), edit = card.find(".action.edit");
        var lastSnapshot = null, pendingStop = false, epoch = 0, renderedInstances = "", commandUnconfirmed = false;
        function notify(message, context) {
            commandUnconfirmed = context === "danger";
            command.text(message);
            // Explicit action results use the existing page alert. Background
            // polling details remain inside the expandable job body.
            $("#alert").removeClass("alert-empty theme-danger theme-info theme-success")
                .addClass("theme-" + context).find(".message").text(message);
        }
        function active(s) { return ["queued", "starting", "bootstrapping", "running", "stopping", "stop_failed"].indexOf(s) >= 0; }
        function configuration(available, confirmed) {
            var direct = available && confirmed;
            var moveFocus = (direct ? summary : edit).is(":focus");
            edit.toggleClass("disabled", !available).toggleClass("d-none", !direct);
            summary.toggleClass("d-none", direct);
            if (moveFocus) (direct ? edit : summary).trigger("focus");
        }
        function controls(anyActive, anyRunning, canEdit, confirmed) {
            var blocked = busy || pendingStop;
            card.find(".job-start[data-fid='0']").toggleClass("d-none", anyActive).removeClass("disabled").prop("disabled", blocked || startUnconfirmed);
            card.find(".job-stop").toggleClass("d-none", !anyActive && !pendingStop).prop("disabled", busy);
            card.find(".view,.alarm,.collect,.download").toggleClass("d-none", !anyRunning);
            configuration(canEdit === true && !anyActive && !blocked, confirmed);
            card.find(".delete,.upload,.export").toggleClass("d-none", anyActive).toggleClass("disabled", blocked).prop("disabled", blocked);
        }
        function summarize(snapshot, stale) {
            var source = stale ? lastSnapshot : snapshot;
            var list = source && Array.isArray(source.instances) ? source.instances : [];
            var counts = { running: 0, queued: 0, bootstrapping: 0, starting: 0, stopping: 0, stopped: 0, failed: 0, stop_failed: 0 };
            list.forEach(function (instance) {
                if (Object.hasOwn(counts, instance.status)) counts[instance.status]++;
            });

            var text = "Status unknown", detail = "Running instances have not been observed yet.";
            if (list.length) {
                text = counts.running + "/" + list.length + " running";
                detail = text;
                if (stale) {
                    text = "Last known: " + text;
                    detail = "Last known state; current state is unconfirmed. " + detail;
                }
            } else if (lastSnapshot) {
                detail = "Current state is unconfirmed.";
            }
            running.text(text).attr("title", detail).toggleClass("is-stale", !!stale && list.length > 0);

            var state = "unknown", label = "Status unknown";
            var failed = counts.failed + counts.stop_failed;
            var starting = counts.queued + counts.bootstrapping + counts.starting;
            if (!stale && list.length) {
                if (failed) {
                    state = "failed";
                    label = failed === list.length ? "Failed" : failed + " failed";
                } else if (starting) {
                    state = "starting";
                    label = starting === list.length ? "Starting" : starting + " starting";
                } else if (counts.running) {
                    state = "running";
                    label = "Running";
                } else if (counts.stopped === list.length) {
                    state = "stopped";
                    label = "Stopped";
                }
            }

            var parts = Object.keys(counts).filter(function (key) { return counts[key]; }).map(function (key) {
                return counts[key] + " " + key.replace("_", " ");
            });
            var breakdown = parts.length > 1 ? parts.join(" · ") : "";
            if (!stale && progress.text() !== breakdown) progress.attr("title", "").text(breakdown);

            var badge = card.find(".job-state");
            if (card.attr("data-list-status") !== state || badge.text() !== label) {
                card.attr("data-list-status", state);
                badge.text(label).attr("data-state", state);
                card[0].dispatchEvent(new CustomEvent("job-list-status-change", {bubbles: true, detail: {status: state}}));
            }
        }
        function render(snapshot, stale, canEdit) {
            startUnconfirmed = !!stale;
            if (snapshot && snapshot.instances && snapshot.instances.length) lastSnapshot = snapshot;
            summarize(snapshot, stale);
            if (!lastSnapshot) {
                controls(false, false, canEdit, false);
                return;
            }
            var anyActive = lastSnapshot.instances.some(function (i) { return active(i.status); });
            var anyRunning = lastSnapshot.instances.some(function (i) { return i.status === "running"; });
            // Keep focused indicators intact when a poll returns unchanged state.
            var instanceKey = JSON.stringify([lastSnapshot.instances, !!stale, busy, pendingStop]);
            if (instanceKey !== renderedInstances) {
                renderedInstances = instanceKey;
                instances.empty();
                lastSnapshot.instances.forEach(function (i) {
                    var state = ["queued", "starting", "bootstrapping", "running", "stopping", "stop_failed", "failed", "stopped"].indexOf(i.status) >= 0 ? i.status : "unknown";
                    var detail = "Instance " + i.fid + ": " + i.status + (i.error ? " - " + i.error : "");
                    if (stale) detail += " (last known state; unconfirmed)";
                    var indicator = $("<button type='button' class='instance-indicator'>")
                        .addClass("state-" + state).toggleClass("is-stale", !!stale);
                    $("<span class='instance-label' aria-hidden='true'>").text(i.fid)
                        .attr("data-state", state.replace("_", " ")).appendTo(indicator);
                    if (anyActive && !active(i.status)) {
                        indicator.addClass("job-start").attr("data-fid", i.fid)
                            .prop("disabled", busy || stale || pendingStop);
                        detail += busy || stale || pendingStop ? "; restart unavailable" : "; click to restart";
                    }
                    indicator.attr("title", detail).attr("aria-label", detail).attr("data-detail", detail).appendTo(instances);
                });
            }
            if (pendingStop && !stale && !anyActive) {
                pendingStop = false;
                commandUnconfirmed = false;
                command.text("");
                return render(lastSnapshot, false, canEdit);
            }
            var confirmed = !stale && snapshot && snapshot.known === true &&
                Array.isArray(snapshot.instances) && snapshot.instances.length === Number(card.attr("data-cores"));
            controls(anyActive, anyRunning, canEdit, !!confirmed);
        }
        function check() {
            if (checking || busy) return;
            checking = true;
            var observedEpoch = epoch;
            $.ajax({url:"/job/" + guid + "/check", method:"POST", global:false, timeout:25000})
                .done(function (data) {
                    if (observedEpoch !== epoch) return;
                    render(data.snapshot, data.stale !== false, data.can_edit);
                    if (!commandUnconfirmed && !pendingStop) command.text("");
                })
                .fail(function (xhr) {
                    if (observedEpoch !== epoch) return;
                    var data = xhr.responseJSON || {};
                    render(data.snapshot, true, data.can_edit);
                    var hasObservation = lastSnapshot && lastSnapshot.instances && lastSnapshot.instances.length;
                    var missing = data.error_kind === "job_missing";
                    var message = missing
                        ? "Job not registered on agent. Check the agent version."
                        : "Cannot refresh status. Check the agent connection.";
                    if (data.error_kind === "run_unrecognized") message = "Previous run or start request is unconfirmed. Start is unavailable.";
                    if (hasObservation) message += " Showing the last known state; current state is unconfirmed.";
                    progress.attr("title", data.error || "Request failed").text(message);
                }).always(function () { checking = false; if (observedEpoch !== epoch) check(); });
        }
        card.on("click", ".job-start,.job-stop", function () {
            if (busy || $(this).prop("disabled")) return;
            var start = $(this).hasClass("job-start"), fid = $(this).attr("data-fid") || "0";
            busy = true; epoch++; if (!start) pendingStop = true;
            card.find(".upload,.export").addClass("d-none");
            configuration(false, false);
            card.find(".delete").addClass("disabled");
            card.find(".job-start,.job-stop").prop("disabled", true);
            commandUnconfirmed = false;
            command.text(start ? "Submitting start..." : "Requesting stop...");
            $.ajax({url:"/job/"+guid+"/"+(start ? "start?fid="+fid : "stop"), method:"POST", global:false, timeout:35000})
                .done(function (data) {
                    notify(start ? "Start accepted; tracking instance progress." : "Stop accepted; waiting for termination.", "info");
                    render(data.snapshot, false);
                })
                .fail(function (xhr) { notify((start ? "Start" : "Stop") + " unconfirmed: " + ((xhr.responseJSON || {}).error || "Request failed"), "danger"); })
                .always(function () { busy = false; card.find(".job-stop").prop("disabled", false); check(); });
        });
        render(null, true); check(); setInterval(check, 3000);
    });
});
