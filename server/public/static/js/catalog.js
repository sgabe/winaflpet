(() => {
    "use strict";
    const catalog = document.getElementById("crash-catalog");
    const editor = document.querySelector("[data-catalog-editor]");
    if (editor) {
        const cancel = document.querySelector(".form-actions a");
        const breadcrumb = document.querySelector(".page-breadcrumb-parent");
        if (cancel && breadcrumb) breadcrumb.href = cancel.href;
    }

    if (catalog) {
        const copyTimers = new WeakMap();
        catalog.addEventListener("click", async event => {
            const button = event.target.closest("[data-copy-sha256]");
            if (!button || button.dataset.copying) return;
            const feedback = document.getElementById(button.getAttribute("aria-describedby"));
            window.clearTimeout(copyTimers.get(button));
            button.dataset.copying = "true";
            button.setAttribute("aria-busy", "true");
            try {
                if (navigator.clipboard && navigator.clipboard.writeText) {
                    await navigator.clipboard.writeText(button.dataset.copySha256);
                } else {
                    // Remote HTTP pages may not expose the Clipboard API.
                    const input = document.createElement("textarea");
                    input.className = "catalog-clipboard-input";
                    input.value = button.dataset.copySha256;
                    input.readOnly = true;
                    const focused = document.activeElement;
                    document.body.append(input);
                    try {
                        input.focus({preventScroll: true});
                        input.select();
                        if (!document.execCommand("copy")) throw new Error("Copy unavailable");
                    } finally {
                        input.remove();
                        focused.focus({preventScroll: true});
                    }
                }
                feedback.textContent = "Copied";
                feedback.classList.remove("sr-only", "is-error");
                button.title = "Copied";
                copyTimers.set(button, window.setTimeout(() => {
                    feedback.textContent = "";
                    feedback.classList.add("sr-only");
                    button.title = "Copy SHA-256";
                    copyTimers.delete(button);
                }, 2500));
            } catch (_) {
                feedback.textContent = "Could not copy. Select the SHA-256 and copy it manually.";
                feedback.classList.remove("sr-only");
                feedback.classList.add("is-error");
                button.title = "Copy SHA-256";
            } finally {
                delete button.dataset.copying;
                button.removeAttribute("aria-busy");
            }
        });
    }

    const pendingPolls = new Map();
    const pendingStates = ["queued", "running"];

    function setError(container, error) {
        let notice = container.querySelector(".catalog-error");
        if (!notice && error) {
            notice = document.createElement("p");
            notice.className = "catalog-error";
            notice.setAttribute("role", "status");
            const state = container.querySelector(".catalog-verification-state");
            state.before(notice);
        }
        if (notice) {
            notice.textContent = error;
            notice.hidden = !error;
        }
        const disclosure = container.querySelector(".catalog-error-summary");
        if (disclosure) disclosure.hidden = !error;
        const heading = container.querySelector("#current-verification-title");
        if (heading) heading.textContent = error ? "Last verification error" : "Verification";
    }

    function enableRetry(container) {
        let control = container.querySelector(".verify");
        if (control.tagName === "BUTTON") {
            const link = document.createElement("a");
            link.className = "action-icon action verify";
            link.href = container.dataset.verificationUrl.replace(/\/verification$/, "/verify");
            link.dataset.method = "POST";
            const icon = document.createElement("i");
            icon.className = "fas fa-check-circle";
            icon.setAttribute("aria-hidden", "true");
            link.append(icon);
            control.replaceWith(link);
            control = link;
        }
        control.classList.remove("disabled");
        control.removeAttribute("aria-disabled");
        control.removeAttribute("aria-busy");
        control.hidden = false;
        control.title = "Verify again";
        control.setAttribute("aria-label", "Verify again");
    }

    function showReload(container, message) {
        const state = container.querySelector(".catalog-verification-state");
        const reload = document.createElement("a");
        reload.href = window.location.href;
        reload.textContent = "Reload this page";
        state.replaceChildren(document.createTextNode(message + " "), reload);
        state.hidden = false;
    }

    function stopPolling(container) {
        const poll = pendingPolls.get(container);
        if (!poll) return;
        window.clearTimeout(poll.timer);
        if (poll.request) poll.request.abort();
        pendingPolls.delete(container);
    }

    function startPolling(container) {
        if (pendingPolls.has(container)) return;
        const control = container.querySelector(".verify");
        if (!control) return;
        control.classList.add("disabled");
        control.setAttribute("aria-disabled", "true");
        control.setAttribute("aria-busy", "true");
        const state = container.querySelector(".catalog-verification-state");
        state.textContent = container.dataset.verificationState === "running" ? "Verification in progress." : "Verification queued.";
        state.hidden = false;
        const guidance = container.querySelector(".catalog-retry-guidance");
        if (guidance) guidance.hidden = true;
        const poll = { deadline: Date.now() + 31 * 60 * 1000, failures: 0, timer: null, request: null };
        pendingPolls.set(container, poll);

        async function readStatus() {
            if (!pendingPolls.has(container)) return;
            if (Date.now() >= poll.deadline || poll.failures >= 5) {
                stopPolling(container);
                container.dataset.verificationState = "";
                enableRetry(container);
                showReload(container, "Could not confirm verification status. Reload to check, or use Verify again.");
                return;
            }
            const controller = new AbortController();
            poll.request = controller;
            const timeout = window.setTimeout(() => controller.abort(), Math.min(8000, poll.deadline - Date.now()));
            try {
                const response = await fetch(container.dataset.verificationUrl, { headers: { Accept: "application/json" }, cache: "no-store", signal: controller.signal });
                if (!response.ok) throw new Error("Status unavailable");
                const result = await response.json();
                if (!result || typeof result.state !== "string" || typeof result.error !== "string" || !["", "done", "failed", "queued", "running"].includes(result.state)) throw new Error("Invalid verification status");
                if (!pendingPolls.has(container)) return;
                poll.failures = 0;
                container.dataset.verificationState = result.state;
                setError(container, result.error);
                if (pendingStates.includes(result.state)) {
                    state.textContent = result.state === "running" ? "Verification in progress." : "Verification queued.";
                } else {
                    stopPolling(container);
                    if (result.state === "done") {
                        control.hidden = true;
                        setError(container, "");
                        const badge = container.querySelector(".card-summary-badge");
                        if (badge) {
                            badge.textContent = "Verified";
                            badge.classList.remove("is-unverified");
                            badge.classList.add("is-verified");
                        }
                        container.classList.remove("unverified");
                        showReload(container, "Verified. Reload to update analysis and groups.");
                    } else {
                        enableRetry(container);
                        state.hidden = true;
                        if (result.error) {
                            let help = container.querySelector(".catalog-retry-guidance");
                            if (!help) {
                                help = document.createElement("p");
                                help.className = "catalog-retry-guidance form-text text-muted";
                                state.before(help);
                            }
                            help.textContent = "Fix the cause on the agent, then use Verify again.";
                            help.hidden = false;
                        }
                    }
                }
            } catch (_) {
                poll.failures++;
            } finally {
                window.clearTimeout(timeout);
                poll.request = null;
                if (pendingPolls.has(container)) poll.timer = window.setTimeout(readStatus, Math.min(2000, Math.max(0, poll.deadline - Date.now())));
            }
        }
        poll.timer = window.setTimeout(readStatus, 2000);
    }

    function resumePending() {
        document.querySelectorAll("[data-verification-url]").forEach(container => {
            if (pendingStates.includes(container.dataset.verificationState)) startPolling(container);
        });
    }
    document.addEventListener("catalog:verification-queued", event => startPolling(event.target.closest("[data-verification-url]")));
    window.addEventListener("pagehide", () => Array.from(pendingPolls.keys()).forEach(stopPolling));
    window.addEventListener("pageshow", resumePending);
    resumePending();

    if (!catalog) return;
    const banner = document.getElementById("catalog-updated");
    let pending = false;
    async function checkRevision() {
        if (pending || document.hidden || !banner.hidden) return;
        pending = true;
        try {
            const response = await fetch("/crashes/revision", {headers: {Accept: "application/json"}, cache: "no-store"});
            if (!response.ok || !(response.headers.get("Content-Type") || "").includes("application/json")) return;
            const data = await response.json();
            if (typeof data.revision === "string" && data.revision !== catalog.dataset.revision) banner.hidden = false;
        } catch (_) {
            // A later poll can recover; keep the current results available.
        } finally {
            pending = false;
        }
    }
    window.setInterval(checkRevision, 30000);
})();
