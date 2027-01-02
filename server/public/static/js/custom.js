import { Collapse, Tooltip } from './bootstrap.bundle.min.js';

$(function () {

    var nav = document.getElementById("navbar");
    var navToggle = document.querySelector('.navbar-toggler[aria-controls="navbar"]');
    if (nav && navToggle) {
        var bar = nav.closest(".navbar");
        var compact = window.matchMedia("(max-width: 980px)");
        var closeMenu = function(restoreFocus) {
            if (navToggle.getAttribute("aria-expanded") !== "true") return;
            Collapse.getOrCreateInstance(nav, { toggle: false }).hide();
            if (restoreFocus) navToggle.focus({ preventScroll: true });
        };

        bar.addEventListener("keydown", function(event) {
            if (event.key !== "Escape" || navToggle.getAttribute("aria-expanded") !== "true") return;
            event.preventDefault();
            closeMenu(true);
        });
        bar.addEventListener("click", function(event) {
            if (event.target === bar) closeMenu(true);
        });
        document.addEventListener("focusin", function(event) {
            if (!bar.contains(event.target)) closeMenu(false);
        });
        compact.addEventListener("change", function() {
            if (!compact.matches) closeMenu(false);
        });
    }

    $(document).ajaxStart(function(){
        $("#wait").attr("style", "display: flex !important");
    });

    $(document).ajaxComplete(function(){
        $("#wait").attr("style", "display: none !important");
    });

    document.querySelectorAll('[data-toggle="tooltip"]').forEach(function (element) {
        Tooltip.getOrCreateInstance(element);
    });

    setInterval(function(){
        $.ajax({
            url: "/user/refresh",
            method: "POST"
        })
    }, 5*60*1000);

    var getFilename = function(jqXHR) {
        var disposition = jqXHR.getResponseHeader("Content-Disposition");

        if (disposition && disposition.indexOf("attachment") !== -1) {
            var filenameRegex = /filename[^;=\n]*=((['"]).*?\2|[^;\n]*)/;
            var matches = filenameRegex.exec(disposition);
            if (matches != null && matches[1]) {
                return matches[1].replace(/['"]/g, "");
            }
        }

        return "";
    }

    var showAlert = function(context, alert) {
        $("#alert").removeClass("alert-empty theme-danger theme-info theme-success theme-warning")
            .addClass("theme-" + context).find(".message").text(alert);
        if (window.matchMedia && window.matchMedia("(prefers-reduced-motion: reduce)").matches) {
            $("html, body").stop(true).scrollTop(0);
        } else {
            $("html, body").animate({ scrollTop: 0 }, "fast");
        }
    }

    var showCheckResult = function(context, success, message) {
        var link = $(context).filter("a.action.check").get(0);
        var card = link ? link.closest(".card.agent") : null;
        var result = card ? card.querySelector(".agent-check-result") : null;
        var text = result ? result.querySelector(".agent-check-result-message") : null;
        if (!text) return;
        result.classList.toggle("is-success", success);
        result.classList.toggle("is-error", !success);
        result.hidden = false;
        text.textContent = message;
        var time = result.querySelector(".agent-check-result-time");
        if (time) {
            var completed = new Date();
            time.dateTime = completed.toISOString();
            time.textContent = "Checked at " + completed.toLocaleTimeString();
        }
    }

    var toggleActions = function(context) {
        $(context).toggleClass("disabled");
        var actions = $(context).closest(".card.job .card-actions, .card.crash .card-actions, .card.agent .card-actions");
        var group = actions.length
            ? actions.find(".action,.job-start,.job-stop,.job-download,.crash-report").not(context)
            : $(context).siblings();
        if (!$(context).is(".play")) {
            group.toggleClass("disabled");
        }
        else if ($(context).is(".last")) {
            group.filter(".disabled").not(".play").toggleClass("disabled");
        }
    }

    function actionMessage(status, data, fallback) {
        if (status === 401) return "Please sign in and try again.";
        if (data && typeof data.error === "string" && data.error.trim()) return data.error;
        if (data && typeof data.alert === "string" && data.alert.trim()) return data.alert;
        return status === 0 ? fallback + " Check your connection and try again." : fallback;
    }

    $("a.job-download,a.crash-report,a.crash-group-download,a.action[data-type='binary']").click(async function(e) {
        e.preventDefault();
        var button = $(this);
        if (button.hasClass("disabled") || button.attr("aria-disabled") === "true") return;
        button.addClass("disabled");
        var report = button.hasClass("crash-report");
        var sample = button.is("[data-type='binary']");
        var fallback = report ? "Could not download the HTML report."
            : sample ? "Could not download the crash sample." : "Could not download crash samples.";
        if (report) showAlert("info", "Generating HTML report...");
        try {
            var response = await fetch(button.attr("href"), {method: button.attr("data-method") || "GET"});
            var type = response.headers.get("Content-Type") || "";
            if (response.status === 401) {
                showAlert("danger", actionMessage(response.status));
                return;
            }
            if (type.includes("application/json")) {
                var data = await response.json();
                var info = response.ok && data && data.context === "info" && !data.error;
                showAlert(info ? "info" : "danger", actionMessage(response.status, data, fallback));
                return;
            }
            var expected = report ? "text/html" : sample ? "application/octet-stream" : "application/zip";
            var filename = getFilename({getResponseHeader: key => response.headers.get(key)});
            if (!response.ok || !type.includes(expected) || ((sample || report) && !filename)) {
                showAlert("danger", fallback);
                return;
            }
            var blob = await response.blob();
            var url = URL.createObjectURL(blob);
            var link = document.createElement("a");
            link.href = url;
            link.download = filename || "crashes.zip";
            document.body.appendChild(link);
            link.click();
            link.remove();
            if (report) showAlert("success", "HTML report downloaded.");
            setTimeout(() => URL.revokeObjectURL(url), 1000);
        } catch (error) {
            showAlert("danger", error instanceof SyntaxError ? fallback : actionMessage(0, null, fallback));
        } finally {
            if (button.attr("aria-disabled") !== "true") button.removeClass("disabled");
        }
    });

    var confirmDialog = document.getElementById("confirm");
    var confirmModal = !!(confirmDialog && typeof confirmDialog.showModal === "function");
    var confirmResolve = null;
    var confirmResult = false;
    var confirmTrigger = null;

    if (confirmModal) {
        confirmDialog.querySelector(".confirm-ok").addEventListener("click", function() {
            confirmResult = true;
            confirmDialog.close();
        });

        confirmDialog.querySelector(".confirm-cancel").addEventListener("click", function() {
            confirmDialog.close();
        });

        confirmDialog.addEventListener("click", function(e) {
            if (e.target === confirmDialog) confirmDialog.close();
        });

        confirmDialog.addEventListener("close", function() {
            var resolve = confirmResolve;
            var target = confirmTrigger;
            confirmResolve = null;
            confirmTrigger = null;
            if (target && target.isConnected && !target.getClientRects().length) {
                var more = target.closest(".card-actions-more");
                target = more ? more.querySelector('[data-bs-toggle="menu"]') : null;
            }
            if (target && target.isConnected && target.getClientRects().length) target.focus();
            if (resolve) resolve(confirmResult);
        });
    }

    var confirmAction = function(link) {
        var title = link.getAttribute("data-confirm-title") || "Delete?";
        var message = link.getAttribute("data-confirm-message") || title;
        if (!confirmModal) return Promise.resolve(window.confirm(message));
        if (confirmResolve || confirmDialog.open) return Promise.resolve(false);
        return new Promise(function(resolve) {
            confirmResolve = resolve;
            confirmResult = false;
            confirmTrigger = link;
            document.getElementById("confirm-title").textContent = title;
            document.getElementById("confirm-message").textContent = message;
            confirmDialog.showModal();
            confirmDialog.querySelector(".confirm-cancel").focus();
        });
    }

    async function runAction(e) {
        var isCustom = $(this).attr("data-method");
        var isDisabled = $(this).is("a.disabled");

        if (isCustom || isDisabled) {
            e.preventDefault();
        }

        if (isCustom && !isDisabled) {
            if (String(isCustom).toUpperCase() === "DELETE") {
                if (!(await confirmAction(this))) return;
                if (!this.isConnected || $(this).is("a.disabled")) return;
            }
            var link = this;
            var isCheckAction = $(link).is("a.action.check");
            var isCheck = isCheckAction && !!link.closest(".card.agent");
            var isCatalogVerify = link.matches("a.verify") && !!document.querySelector("#crash-catalog, [data-catalog-editor]");
            var verificationQueued = false;
            var fallback = "The action failed.";
            if (isCheck) fallback = "Connection check failed.";
            else if (isCheckAction) fallback = "The selected instance’s state could not be confirmed.";
            else if (link.matches(".verify")) fallback = "Crash verification failed.";
            else if (link.matches(".collect")) fallback = "Could not collect crashes.";
            else if (link.matches(".alarm")) fallback = "Could not enable email alerts.";
            else if (link.matches(".plot")) fallback = "Could not generate plots.";
            else if (link.matches(".delete")) fallback = "Deletion failed.";
            var ariaDisabled = link.getAttribute("aria-disabled");
            if (isCheck || isCatalogVerify) {
                link.classList.add("disabled");
                link.setAttribute("aria-disabled", "true");
                link.setAttribute("aria-busy", "true");
            }
            $.ajax({
                url: $(this).attr('href'),
                method: $(this).attr("data-method"),
                context: $(this),
                dataType: "json",
                global: !isCheck,
                statusCode: {
                    401: function() {
                        setTimeout(function() {
                            window.location.href = "/user/login";
                        }, 1000*2)
                    }
                },
            }).done(function(data) {
                if (!data || typeof data.context !== "string" || typeof data.alert !== "string" || data.error) {
                    var message = actionMessage(200, data, fallback);
                    if (isCheck) showCheckResult(link, false, message);
                    else showAlert("danger", message);
                    return;
                }
                if (isCheck) {
                    showCheckResult(link, data.context === "success", data.alert);
                    return;
                }
                if (data.context === "success" && link.matches("a.plot")) {
                    if (!link.closest(".fuzzer[hidden]")) window.location.assign(link.href);
                    return;
                }
                showAlert(data.context, data.alert);
                if (isCatalogVerify && (data.context === "info" || data.context === "success")) {
                    verificationQueued = true;
                    link.title = "Verification queued";
                    link.setAttribute("aria-label", "Verification queued");
                    var verification = link.closest("[data-verification-url]");
                    if (verification) {
                        verification.dataset.verificationState = "queued";
                        verification.dispatchEvent(new Event("catalog:verification-queued", { bubbles: true }));
                    }
                    return;
                }
                if (data.context === "success") {
                    if (link.matches(".catalog-card a.delete")) {
                        var actions = link.closest(".card-actions");
                        actions.inert = true;
                        actions.querySelectorAll("a,button").forEach(function(control) {
                            control.classList.add("disabled");
                            control.setAttribute("aria-disabled", "true");
                            if (control.tagName === "BUTTON") control.disabled = true;
                        });
                    } else {
                        toggleActions(this);
                    }
                    if ($(this).is("a.verify") || $(this).is("a.play") || $(this).is("a.delete")) {
                        setTimeout(function() {
                            location.reload()
                        }, 1000*5);
                    }
                }
            }).fail(function(jqXHR) {
                var message = actionMessage(jqXHR.status, jqXHR.responseJSON, fallback);
                if (isCheck) showCheckResult(link, false, message);
                else showAlert("danger", message);
            }).always(function() {
                if (!isCheck && (!isCatalogVerify || verificationQueued)) return;
                link.classList.remove("disabled");
                link.removeAttribute("aria-busy");
                if (ariaDisabled === null) link.removeAttribute("aria-disabled");
                else link.setAttribute("aria-disabled", ariaDisabled);
            });
        }
    }

    $("a.action").not("[data-type=binary], .catalog-card a.verify, .catalog-verification a.verify").click(runAction);
    $(document).on("click", ".catalog-card a.verify, .catalog-verification a.verify", runAction);

    $("#alert .btn-close").on("click", function() {
        $("#alert").addClass("alert-empty");
    });

    initPlotRefresh();

    $("form.create").submit(function(e) {
        e.preventDefault();

        var fallback = this.id === "createAgent" ? "Could not create the agent." : "Could not create the job.";
        var fields = $(this).serializeArray();
        if (this.id === "createAgent" && !this.elements.status.checked) {
            fields.push({ name: "status", value: "0" });
        }

        $.ajax({
            url: $(this).attr("action"),
            method: "PUT",
            data: fields,
            dataType: "json",
        }).done(function(data) {
            if (data && !data.error && typeof data.context === "string" && typeof data.alert === "string") showAlert(data.context, data.alert);
            else showAlert("danger", actionMessage(200, data, fallback));
        }).fail(function(xhr) {
            showAlert("danger", actionMessage(xhr.status, xhr.responseJSON, fallback));
        });
    });

    $("#autoresume").change(function() {
        if($(this).is(":checked")) {
            $("#skipCrashes").prop("checked", true);
        }
    });

    var cards = document.getElementById("cards");
    if (cards && $.fn.masonry) {
        var coarsePointer = window.matchMedia("(pointer: coarse)").matches;
        var options = { itemSelector: '.col' };
        if (coarsePointer) options.transitionDuration = 0;
        $(cards).masonry(options);

        var pendingLayout = false;
        function layoutCards() {
            pendingLayout = false;
            // Masonry falls back to the full row width if its first item is hidden.
            $(cards).masonry({
                columnWidth: cards.querySelector(":scope > .col:not(.d-none)")
            });
        }

        // Filter restoration and status updates can resize a card without a collapse event.
        var observer = new ResizeObserver(function() {
            if (coarsePointer) {
                // Waiting another frame can leave a neighboring card over a touch target.
                layoutCards();
            } else if (!pendingLayout) {
                pendingLayout = true;
                requestAnimationFrame(layoutCards);
            }
        });
        cards.querySelectorAll(":scope > .col > .card").forEach(function(card) {
            observer.observe(card);
        });
    }

});

var filterCardsEmpty = null;
var filterCardsConfig = "all";
var filterCardsToolbar = null;
var filterCardsAgent = "all";
var filterCardsJob = "all";
var filterCardsRisk = "all";
var filterCardsFunction = "all";

function cardListAgent(column) {
    var job = column.querySelector(".card.job");
    var id = job ? job.getAttribute("data-agent-id") : "";
    return id ? String(id) : "";
}

function cardListJob(column) {
    var crash = column.querySelector(".card.crash");
    var id = crash ? crash.getAttribute("data-job-id") : "";
    return id ? String(id) : "";
}

function cardListRisk(column) {
    var crash = column.querySelector(".card.crash");
    if (!crash || crash.classList.contains("unverified")) return "na";
    var risk = crash.getAttribute("data-risk");
    return ["high", "medium", "low", "none", "na"].indexOf(risk) >= 0 ? risk : "na";
}

function cardListFunction(column) {
    var crash = column.querySelector(".card.crash");
    var name = crash ? crash.getAttribute("data-function") : "";
    return name ? String(name) : "";
}

function cardListFunctionMatch(column, selected) {
    if (selected === "all") return true;
    var name = cardListFunction(column);
    if (selected === "missing") return name === "";
    return name !== "" && selected === "fn:" + name;
}

function cardListBindSelect(select, items, change) {
    items.forEach(function(item) {
        select.appendChild(new Option(item.label, item.id));
    });
    select.addEventListener("change", function() {
        change(select.value);
    });
}

function bindJobPicker(source, label, buttons, selected) {
    var picker = document.getElementById("tpl-job-filter").content.firstElementChild.cloneNode(true);
    var trigger = picker.querySelector(".job-filter-trigger");
    var dialog = picker.querySelector("dialog");
    var choices = picker.querySelector(".job-filter-choices");
    picker.querySelector(".job-filter-prefix").textContent = label;
    var heading = "Filter by " + label.toLowerCase();
    dialog.querySelector("h2").textContent = heading;
    dialog.setAttribute("aria-label", heading);
    source.replaceWith(picker);
    buttons.forEach(function(button) { choices.appendChild(button); });

    picker.refresh = function() {
        var current = buttons.find(selected);
        buttons.forEach(function(button) {
            button.setAttribute("aria-pressed", String(button === current));
        });
        var text = current.querySelector(".card-list-filter-label").textContent;
        if (current.dataset.status === "all") text = "All jobs";
        trigger.querySelector(".job-filter-label").textContent = text;
        trigger.querySelector(".job-filter-count").textContent = current.querySelector(".card-list-filter-count").textContent;
        trigger.classList.toggle("is-filtered", current !== buttons[0]);
        trigger.dataset.status = current.dataset.status || "all";
        trigger.title = text;
    };

    picker.refresh();

    function placeDialog() {
        var box = trigger.getBoundingClientRect();
        dialog.style.setProperty("--filter-left", box.left + "px");
        dialog.style.setProperty("--filter-top", box.bottom + 6 + "px");
    }

    trigger.addEventListener("click", function() {
        placeDialog();
        trigger.setAttribute("aria-expanded", "true");
        dialog.showModal();
        window.addEventListener("resize", placeDialog);
        buttons.find(selected).focus();
    });
    dialog.addEventListener("close", function() {
        window.removeEventListener("resize", placeDialog);
        trigger.setAttribute("aria-expanded", "false");
        trigger.focus({ preventScroll: true });
    });
    dialog.querySelector(".job-filter-heading button").addEventListener("click", function() { dialog.close(); });
    dialog.addEventListener("click", function(event) {
        if (event.target !== dialog) return;
        var box = dialog.getBoundingClientRect();
        if (event.clientX < box.left || event.clientX > box.right || event.clientY < box.top || event.clientY > box.bottom) dialog.close();
    });
    choices.addEventListener("click", function(event) {
        if (event.target.closest("button")) dialog.close();
    });
    choices.addEventListener("keydown", function(event) {
        var index = buttons.indexOf(event.target);
        if (event.key === "ArrowDown") index = (index + 1) % buttons.length;
        else if (event.key === "ArrowUp") index = (index + buttons.length - 1) % buttons.length;
        else if (event.key === "Home") index = 0;
        else if (event.key === "End") index = buttons.length - 1;
        else return;
        event.preventDefault();
        buttons[index].focus();
    });
}

function cardListBindStatus(button, value, selector) {
    button.filterValue = value;
    button.filterSelector = selector;
    button.filterCount = button.querySelector(".card-list-filter-count");
    button.addEventListener("click", function() {
        filterCardsConfig = value;
        filterCards();
    });
    return button;
}

function cardListJobItems(columns) {
    var items = [];
    columns.forEach(function(column) {
        var id = cardListJob(column);
        if (!id || items.some(function(job) { return job.id === id; })) return;
        var summaryLabel = column.querySelector(".card.crash .card-summary-label");
        if (summaryLabel && summaryLabel.dataset.listLabel) {
            items.push({ id: id, label: summaryLabel.dataset.listLabel });
            return;
        }
        var name = summaryLabel ? String(summaryLabel.textContent).replace(/\s+/g, " ").trim() : "";
        items.push({ id: id, label: name && name !== "Job #" + id ? name + " (#" + id + ")" : "Job #" + id });
    });
    return items;
}

function cardListAgentItems(columns) {
    var items = [];
    columns.forEach(function(column) {
        var id = cardListAgent(column);
        if (!id || items.some(function(agent) { return agent.id === id; })) return;
        var summaryLabel = column.querySelector(".card.job .card-summary-label");
        if (summaryLabel && summaryLabel.dataset.listLabel) {
            items.push({ id: id, label: summaryLabel.dataset.listLabel });
            return;
        }
        var host = column.querySelector(".card.job .card-summary .host");
        var name = host ? String(host.textContent).replace(/\s+/g, " ").trim() : "";
        items.push({ id: id, label: name ? name + " (#" + id + ")" : "Agent #" + id });
    });
    return items;
}

function cardListFunctionItems(columns) {
    var names = [];
    var missing = false;
    columns.forEach(function(column) {
        if (!column.querySelector(".card.crash")) return;
        var name = cardListFunction(column);
        if (!name) missing = true;
        else if (names.indexOf(name) < 0) names.push(name);
    });
    names.sort(function(a, b) {
        return a < b ? -1 : a > b ? 1 : 0;
    });
    var items = names.map(function(name) {
        return { id: "fn:" + name, label: name };
    });
    if (missing) items.push({ id: "missing", label: "No recorded function" });
    return items;
}

function cardListConfig(column) {
    if (column.querySelector(".card.agent .card-summary-badge.is-enabled")) return "enabled";
    if (column.querySelector(".card.agent .card-summary-badge.is-disabled")) return "disabled";
    var crash = column.querySelector(".card.crash");
    if (crash) {
        if (crash.classList.contains("unverified")) return "unverified";
        if (crash.classList.contains("unavailable")) return "unavailable";
        return "verified";
    }
    var job = column.querySelector(".card.job");
    if (job) {
        var status = job.getAttribute("data-list-status");
        return ["running", "starting", "failed", "stopped"].indexOf(status) >= 0 ? status : "unknown";
    }
    return "";
}

function cardListCounts(selector) {
    var cards = document.getElementById("cards");
    var counts = { total: 0 };
    if (!cards) return counts;
    Array.prototype.forEach.call(cards.children, function(child) {
        if (!child.classList.contains("col") || !child.querySelector(selector)) return;
        var key = cardListConfig(child);
        counts.total++;
        counts[key] = (counts[key] || 0) + 1;
    });
    return counts;
}

function updateCardListToolbar() {
    var cards = document.getElementById("cards");
    if (!filterCardsToolbar || !cards) return;
    var counts = {};
    filterCardsToolbar.buttons.forEach(function(button) {
        button.setAttribute("aria-pressed", String(button.filterValue === filterCardsConfig));
        if (!counts[button.filterSelector]) counts[button.filterSelector] = cardListCounts(button.filterSelector);
        var value = String(counts[button.filterSelector][button.filterValue === "all" ? "total" : button.filterValue] || 0);
        if (button.filterCount.textContent !== value) button.filterCount.textContent = value;
    });
    filterCardsToolbar.querySelectorAll(".job-filter").forEach(function(picker) {
        picker.refresh();
    });
}

function cardListFiltered() {
    var search = document.getElementById("search");
    return !!(search && String(search.value).trim()) || [filterCardsConfig, filterCardsAgent, filterCardsJob, filterCardsRisk, filterCardsFunction].some(function(value) {
        return value !== "all";
    });
}

function clearCardFilters() {
    var search = document.getElementById("search");
    if (search) search.value = "";
    filterCardsConfig = filterCardsAgent = filterCardsJob = filterCardsRisk = filterCardsFunction = "all";
    if (filterCardsToolbar) {
        filterCardsToolbar.querySelectorAll("select").forEach(function(select) {
            select.value = "all";
        });
    }
    var target = search && search.getClientRects().length ? search : filterCardsToolbar && filterCardsToolbar.querySelector("button, select");
    if (target) target.focus();
    filterCards();
}

var filterCards = function() {
    var cards = document.getElementById("cards");
    if (!cards) return;

    var search = document.getElementById("search");
    var query = (search && search.value ? String(search.value) : "").trim().toLowerCase();
    var columns = Array.prototype.filter.call(cards.children, function(child) {
        return child.classList.contains("col");
    });

    var visible = 0;
    columns.forEach(function(column) {
        var match = (filterCardsConfig === "all" || cardListConfig(column) === filterCardsConfig) && (filterCardsAgent === "all" || cardListAgent(column) === filterCardsAgent) && (filterCardsJob === "all" || cardListJob(column) === filterCardsJob) && (filterCardsRisk === "all" || cardListRisk(column) === filterCardsRisk) && cardListFunctionMatch(column, filterCardsFunction) && (!query || Array.prototype.some.call(
            column.querySelectorAll(".card-header, .card-body"),
            function(part) {
                return String(part.textContent).toLowerCase().indexOf(query) !== -1;
            }
        ));
        column.classList.toggle("d-none", !match);
        if (match) visible++;
    });

    if (columns.length && !filterCardsEmpty && cards.parentNode) {
        var noun = cards.querySelector(".card.agent") ? "agents" : cards.querySelector(".card.job") ? "jobs" : cards.querySelector(".card.crash") ? "crashes" : "cards";
        filterCardsEmpty = document.getElementById("tpl-card-list-empty").content.firstElementChild.cloneNode(true);
        filterCardsEmpty.querySelector("h2").textContent = "No matching " + noun;
        filterCardsEmpty.querySelector("p").textContent = "No " + noun + " on this page match the current search and filters.";
        cards.parentNode.insertBefore(filterCardsEmpty, cards.nextSibling);
    }
    var filtered = cardListFiltered();
    var results = document.querySelector(".card-list-results");
    var count = results.querySelector('[role="status"]');
    var text = (filtered ? visible + " of " : "") + columns.length + " on this page";
    if (count.textContent !== text) count.textContent = text;
    results.querySelector("button").hidden = !filtered;
    if (filterCardsEmpty) {
        filterCardsEmpty.hidden = !(filtered && columns.length && visible === 0);
    }

    updateCardFoldTools();
    updateCardListToolbar();
}

$(window).on('load', function() {
    filterCards();
})

$(function () {
    var stats = document.querySelector("#content.job-stats");
    if (!stats) return;

    var template = function(id) {
        var source = document.getElementById(id);
        return source && source.content ? source.content.firstElementChild : null;
    };
    var sources = {
        toolbar: template("tpl-job-stats-toolbar"),
        actions: template("tpl-job-instance-actions"),
        toggle: template("tpl-job-definitions-toggle"),
        definition: template("tpl-job-stat-definition"),
        picker: template("tpl-job-instance-picker"),
        tile: template("tpl-job-instance-tile")
    };
    if (Object.keys(sources).some(function(key) { return !sources[key]; })) return;

    var panels = Array.prototype.slice.call(stats.querySelectorAll(".card.fuzzer"));
    var toolbar = null;

    var overview = document.querySelector(".job-overview");
    var cores = String(overview ? overview.getAttribute("data-cores") || "" : "").trim();
    cores = /^\d+$/.test(cores) ? Number(cores) : 0;
    if (!Number.isSafeInteger(cores) || cores > 4096) cores = 0;
    var banner = String(overview ? overview.getAttribute("data-banner") || "" : "").replace(/\s+/g, " ").trim();
    var fids = panels.map(function(panel) {
        var fid = String(panel.getAttribute("data-fid") || "").trim();
        return /^\d+$/.test(fid) ? Number(fid) : 0;
    });
    var configured = cores > 0 && panels.length > 0 && fids.every(function(fid, index) {
        return Number.isSafeInteger(fid) && fid >= 1 && fid <= cores && fids.indexOf(fid) === index;
    });
    var total = configured ? cores : panels.length;

    var definitionsToggle = sources.toggle.cloneNode(true);
    if (panels.length) {
        var definitions = [];
        var checkbox = definitionsToggle.querySelector("input");
        checkbox.addEventListener("change", function() {
            definitions.forEach(function(definition) {
                definition.hidden = !checkbox.checked;
            });
        });
        panels.forEach(function(panel) {
            panel.querySelectorAll(".job-stat-count").forEach(function(count) {
                var text = String(count.textContent).trim();
                if (/^\d+$/.test(text)) count.textContent = text.replace(/\B(?=(\d{3})+(?!\d))/g, ",");
            });
            panel.querySelectorAll('[data-toggle="tooltip"][title], [data-toggle="tooltip"][data-bs-original-title]').forEach(function(label) {
                var item = label.closest("li.list-group-item");
                if (!item || !panel.contains(item)) return;
                var text = (label.getAttribute("title") || label.getAttribute("data-bs-original-title") || "").replace(/\s+/g, " ").trim();
                if (!text || label.jobStatDefinition) return;
                var definition = sources.definition.cloneNode(true);
                definition.hidden = !checkbox.checked;
                definition.textContent = text;
                label.jobStatDefinition = definition;
                item.appendChild(definition);
                definitions.push(definition);
            });

            var header = panel.querySelector(":scope > .card-header");
            if (!header) return;
            var group = sources.actions.cloneNode(true);
            var footer = panel.querySelector(":scope > .card-footer");
            var actions = footer ? footer.querySelector(".card-actions") : null;
            if (actions) {
                group.appendChild(actions);
                if (!footer.children.length) footer.hidden = true;
            }
            header.appendChild(group);
        });

        toolbar = sources.toolbar.cloneNode(true);
        toolbar.querySelector(".job-stats-toolbar-label").textContent = configured
            ? "Fuzzer instances (" + panels.length + " of " + cores + " with statistics)"
            : "Fuzzer instances (" + panels.length + ")";
        var hint = toolbar.querySelector(".job-stats-toolbar-hint");
        if (total > 1) {
            hint.textContent = configured && panels.length < cores
                ? "Select an instance to see its statistics. Dashed tiles are instances with no statistics received and can't be selected."
                : "Select an instance to see its statistics.";
        } else {
            hint.remove();
        }

        stats.prepend(toolbar);
    }

    if (!panels.length) return;

    var picker = sources.picker.cloneNode(true);

    var viewPath = /^\/job\/[^/]+\/view$/.test(window.location.pathname);
    var validFID = function(value) {
        return /^[1-9]\d*$/.test(value) && Number.isSafeInteger(Number(value)) ? Number(value) : 0;
    };
    var panelFids = panels.map(function(panel) {
        return validFID(String(panel.getAttribute("data-fid") || "").trim());
    });
    var uniqueFID = function(panel) {
        var fid = panelFids[panels.indexOf(panel)];
        return fid && panelFids.indexOf(fid) === panelFids.lastIndexOf(fid) ? fid : 0;
    };
    var requestedFID = 0;
    if (viewPath) {
        try {
            var requested = new URLSearchParams(window.location.search).getAll("fid");
            requestedFID = requested.length === 1 ? validFID(requested[0]) : 0;
        } catch (error) {
            requestedFID = 0;
        }
    }
    var remember = function(target) {
        if (!viewPath) return;
        var fid = uniqueFID(target);
        try {
            var url = new URL(window.location.href);
            var current = url.searchParams.getAll("fid");
            if (current.length === 1 && current[0] === String(fid)) return;
            if (fid) url.searchParams.set("fid", String(fid));
            else url.searchParams.delete("fid");
            window.history.replaceState(window.history.state, "", url.pathname + url.search + url.hash);
        } catch (error) {}
    };

    var select = function(target) {
        remember(target);
        var group = target.querySelector(".job-instance-actions");
        if (group) group.prepend(definitionsToggle);
        panels.forEach(function(panel) {
            panel.hidden = panel !== target;
        });
        available.forEach(function(tile) {
            tile.button.setAttribute("aria-pressed", String(tile.panel === target));
            tile.button.tabIndex = tile.panel === target ? 0 : -1;
        });
    };

    var entries = [];
    panels.forEach(function(panel, index) {
        if (!panel.id) panel.id = "job-instance-" + index;
    });
    if (configured) {
        for (var fid = 1; fid <= cores; fid++) {
            var at = fids.indexOf(fid);
            entries.push({ number: fid, panel: at >= 0 ? panels[at] : null });
        }
    } else {
        panels.forEach(function(panel, index) {
            var number = fids[index];
            if (!Number.isSafeInteger(number) || number < 1) number = "?";
            entries.push({ number: number, panel: panel });
        });
    }

    var tiles = entries.map(function(entry) {
        var button = sources.tile.cloneNode(true);
        var tile = { button: button, panel: entry.panel };
        if (!configured) button.querySelector(".job-instance-tile-mark").remove();
        button.appendChild(document.createTextNode(String(entry.number)));
        if (!entry.panel) {
            var missing = (banner || "Instance ") + entry.number + ": No statistics received";
            button.classList.add("is-missing");
            button.disabled = true;
            button.title = missing;
            button.setAttribute("aria-label", missing);
            picker.appendChild(button);
            return tile;
        }
        var name = entry.panel.querySelector(".job-instance-name");
        var label = (name ? name.textContent : "").replace(/\s+/g, " ").trim();
        if (configured) {
            button.classList.add("is-available");
            label = (label || (banner || "Instance ") + entry.number) + ": Statistics available";
        }
        button.title = label;
        button.setAttribute("aria-label", (entry.number === "?" ? "Instance ID unavailable" : "Instance " + entry.number) + ": " + label);
        button.setAttribute("aria-controls", entry.panel.id);
        button.addEventListener("click", function() {
            select(entry.panel);
        });
        button.addEventListener("keydown", function(e) {
            if (e.defaultPrevented || e.ctrlKey || e.metaKey || e.altKey) return;
            var index = available.indexOf(tile);
            var count = available.length;
            var target;
            if (e.key === "ArrowRight") target = (index + 1) % count;
            else if (e.key === "ArrowLeft") target = (index + count - 1) % count;
            else if (e.key === "Home") target = 0;
            else if (e.key === "End") target = count - 1;
            else return;
            e.preventDefault();
            select(available[target].panel);
            available[target].button.focus();
        });
        picker.appendChild(button);
        return tile;
    });
    var available = tiles.filter(function(tile) {
        return tile.panel;
    });

    if (toolbar && toolbar.parentNode) {
        toolbar.parentNode.insertBefore(picker, toolbar.nextSibling);
    } else {
        stats.insertBefore(picker, stats.firstChild);
    }
    var initial = requestedFID && panels.find(function(panel) {
        return uniqueFID(panel) === requestedFID;
    });
    if (requestedFID && !initial) {
        var notice = document.createElement("p");
        notice.className = "form-notice is-warning mb-3";
        notice.textContent = "No statistics could be identified for the requested instance " + requestedFID + ".";
        toolbar.before(notice);
        initial = panels.find(uniqueFID) || panels[0];
    }
    select(initial || panels[0]);
});

$(function () {
    var forms = Array.prototype.slice.call(document.querySelectorAll("form.settings-panel"));
    var template = function(id) {
        var source = document.getElementById(id);
        return source && source.content ? source.content.firstElementChild : null;
    };
    var sources = {
        navigation: template("tpl-settings-navigation"),
        link: template("tpl-settings-navigation-link"),
        note: template("tpl-settings-navigation-note"),
        marker: template("tpl-form-required-marker"),
        intro: template("tpl-job-form-intro")
    };
    if (Object.keys(sources).some(function(key) { return !sources[key]; })) return;

    forms.forEach(function(form, formIndex) {
        var previous = form.previousElementSibling;
        if (previous && previous.matches("nav.settings-navigation")) return;

        var sections = Array.prototype.filter.call(form.children, function(child) {
            return child.matches("fieldset.settings-section") && Array.prototype.some.call(child.children, function(part) {
                return part.tagName === "LEGEND";
            });
        });
        if (sections.length < 4 || !form.parentNode) return;

        var prefix = form.id || "settings-form-" + (formIndex + 1);
        var jobForm = form.id === "createJob" || form.id === "editJob";
        var nav = sources.navigation.cloneNode(true);

        var links = [];
        var advanced = null;
        var sectionIcons = {
            "General": "info-circle",
            "Tool locations": "wrench",
            "Input & output": "folder-open",
            "Instrumentation & target": "crosshairs",
            "Advanced": "cog"
        };
        var sectionFields = function(section) {
            return Array.prototype.filter.call(section.querySelectorAll("input, select, textarea"), function(control) {
                return control.tagName !== "INPUT" || ["hidden", "button", "submit", "reset", "image"].indexOf(control.type) < 0;
            }).length;
        };
        var frame = 0;
        var schedule = function() {
            if (!frame) frame = window.requestAnimationFrame(updateCurrent);
        };
        var locationHash = function() {
            try {
                return decodeURIComponent(window.location.hash.slice(1));
            } catch (error) {
                return window.location.hash.slice(1);
            }
        };
        var updateCurrent = function() {
            frame = 0;
            var root = document.documentElement;
            var hash = locationHash();
            var active = 0;
            var target = -1;
            sections.forEach(function(section, index) {
                var top = section.getBoundingClientRect().top;
                var margin = parseFloat(window.getComputedStyle(section).scrollMarginTop) || 0;
                if (top <= Math.max(100, margin) + 1) active = index;
                if (section.id === hash && top >= 0 && top < window.innerHeight) target = index;
            });
            var scrollable = root.scrollHeight > window.innerHeight + 2;
            var bottom = scrollable && window.innerHeight + window.scrollY >= root.scrollHeight - 2;
            if (target >= 0 && (bottom || !scrollable)) active = target;
            else if (bottom) active = sections.length - 1;
            links.forEach(function(link, index) {
                if (index === active) link.setAttribute("aria-current", "location");
                else link.removeAttribute("aria-current");
            });
        };

        sections.forEach(function(section, sectionIndex) {
            var legend = Array.prototype.find.call(section.children, function(part) {
                return part.tagName === "LEGEND";
            });
            if (!section.id) {
                var base = prefix + "-section-" + (sectionIndex + 1);
                var id = base;
                var suffix = 2;
                while (document.getElementById(id)) {
                    id = base + "-" + suffix;
                    suffix++;
                }
                section.id = id;
            }

            var link = sources.link.cloneNode(true);
            link.setAttribute("href", "#" + section.id);
            var text = String(section.getAttribute("data-section-name") || legend.textContent).replace(/\s+/g, " ").trim() || "Section " + (sectionIndex + 1);
            if (jobForm) {
                var icon = link.querySelector(".settings-navigation-icon");
                if (Object.prototype.hasOwnProperty.call(sectionIcons, text)) {
                    icon.className = "fas fa-" + sectionIcons[text] + " settings-navigation-icon";
                } else {
                    icon.remove();
                }
                link.querySelector(".settings-navigation-text").textContent = text;
                var count = link.querySelector(".settings-navigation-count");
                if (text === "Advanced") advanced = { section: section, count: count };
                else count.textContent = String(sectionFields(section));
            } else {
                link.textContent = text;
            }
            nav.appendChild(link);
            links.push(link);

            if (!jobForm) return;
            if (!legend.hasAttribute("tabindex")) legend.setAttribute("tabindex", "-1");
            link.addEventListener("click", function(e) {
                if (e.defaultPrevented || e.button !== 0 || e.ctrlKey || e.metaKey || e.shiftKey || e.altKey) return;
                setTimeout(function() {
                    if (legend.isConnected) legend.focus({ preventScroll: true });
                    schedule();
                }, 0);
            });
        });

        if (jobForm) {
            var required = 0;
            Array.prototype.forEach.call(form.elements, function(control) {
                if (!control.hasAttribute("required") || !control.labels) return;
                Array.prototype.forEach.call(control.labels, function(text) {
                    if (text.querySelector(".form-required-marker")) return;
                    text.appendChild(sources.marker.cloneNode(true));
                });
                required++;
            });
            var note = template(form.id === "editJob" ? "tpl-job-edit-navigation-note" : "tpl-job-create-navigation-note") || sources.note;
            if (required) nav.appendChild(note.cloneNode(true));

            if (!form.querySelector(":scope > .job-form-intro")) {
                form.insertBefore(sources.intro.cloneNode(true), sections[0]);
            }

            Array.prototype.forEach.call(form.querySelectorAll('input[type="text"]'), function(input) {
                if (input.name === "name" || input.name === "desc") return;
                input.setAttribute("spellcheck", "false");
            });

            if (advanced) {
                var countChecked = function() {
                    advanced.count.textContent = advanced.section.querySelectorAll('input[type="checkbox"]:checked').length + " on";
                };
                advanced.section.addEventListener("change", function(e) {
                    if (e.target.type === "checkbox") countChecked();
                });
                countChecked();
            }

            window.addEventListener("scroll", schedule, { passive: true });
            window.addEventListener("resize", schedule, { passive: true });
            window.addEventListener("hashchange", schedule);
            window.addEventListener("load", schedule);
        }

        form.parentNode.insertBefore(nav, form);
        if (form.parentNode.classList.contains("settings-form-layout")) {
            form.parentNode.classList.add("has-section-navigation");
        }
        if (jobForm) {
            updateCurrent();
            var initialHash = locationHash();
            var initial = initialHash ? sections.filter(function(section) {
                return section.id === initialHash;
            })[0] : null;
            if (initial) {
                var reveal = function() {
                    window.requestAnimationFrame(function() {
                        if (!initial.isConnected || locationHash() !== initialHash || Math.abs(window.scrollY) > 1) return;
                        initial.scrollIntoView({ block: "start" });
                        updateCurrent();
                    });
                };
                if (document.readyState === "complete") reveal();
                else window.addEventListener("load", reveal, { once: true });
            }
        }
    });
});

$(function () {
    document.querySelectorAll(".card.job").forEach(function(card) {
        var tiles = card.querySelector(".instance-progress");
        var marks = card.querySelector(".job-instance-marks");
        function syncMarks() {
            var labels = tiles.querySelectorAll(".instance-label");
            var summary = [];
            var fragment = document.createDocumentFragment();
            labels.forEach(function(label) {
                var mark = document.createElement("span");
                mark.dataset.state = label.dataset.state;
                mark.title = "Instance " + label.textContent + ": " + label.dataset.state;
                if (label.parentElement.classList.contains("is-stale")) {
                    mark.classList.add("is-stale");
                    mark.title += " (stale)";
                }
                summary.push(mark.title);
                fragment.appendChild(mark);
            });
            marks.replaceChildren(fragment);
            marks.setAttribute("aria-label", summary.join(", "));
        }
        new MutationObserver(syncMarks).observe(tiles, { childList: true });
        syncMarks();
    });
});

function cardFoldItems(cards) {
    var items = [];
    Array.prototype.forEach.call(cards.children, function(column) {
        if (!column.classList.contains("col")) return;
        var toggle = column.querySelector(".card-summary .card-toggle, .catalog-heading .card-toggle");
        if (!toggle) return;
        var target = toggle.getAttribute("aria-controls") || toggle.getAttribute("data-bs-target") || toggle.getAttribute("data-target") || toggle.getAttribute("href") || "";
        var id = target.replace(/^#/, "");
        if (!id) return;
        var panel = Array.prototype.filter.call(column.querySelectorAll(".collapse"), function(candidate) {
            return candidate.id === id;
        })[0];
        if (!panel) return;
        for (var parent = panel.parentElement; parent && parent !== column; parent = parent.parentElement) {
            if (parent.classList.contains("collapse")) return;
        }
        items.push({
            column: column,
            panel: panel,
            visible: !column.classList.contains("d-none") && !column.hidden
        });
    });
    return items;
}

function updateCardFoldTools() {
    var tools = document.querySelector(".card-fold-tools");
    var cards = document.getElementById("cards") || document.getElementById("catalog-cards");
    if (!tools || !cards) return;
    var button = tools.querySelector("button");
    if (!button) return;
    var panels = cardFoldItems(cards).filter(function(item) {
        return item.visible;
    }).map(function(item) {
        return item.panel;
    });
    if (panels.some(function(panel) { return panel.classList.contains("collapsing"); })) {
        button.disabled = true;
        return;
    }
    var open = panels.length > 0 && panels.every(function(panel) {
        return panel.classList.contains("show");
    });
    button.disabled = panels.length === 0;
    button.textContent = open ? "Collapse all" : "Expand all";
    button.setAttribute("aria-label", open ? "Collapse all shown cards" : "Expand all shown cards");
    button.setAttribute("aria-pressed", String(open));
}

$(function () {
    var cards = document.getElementById("cards");
    if (!cards || !cards.parentNode || filterCardsToolbar) return;
    var columns = Array.prototype.filter.call(cards.children, function(child) {
        return child.classList.contains("col");
    });
    if (!columns.length) return;

    var rendered = cards.parentNode.querySelector(".card-list-toolbar");
    if (!rendered) return;
    cards.parentNode.querySelector(".card-list-results button").addEventListener("click", clearCardFilters);
    var renderedSearch = rendered.querySelector(".card-list-search input");
    if (renderedSearch) renderedSearch.addEventListener("input", function() { filterCards(); });
    var renderedSelector = rendered.matches(".agent-list-toolbar") ? ".card.agent" : rendered.matches(".job-list-toolbar") ? ".card.job" : ".card.crash";
    rendered.buttons = Array.prototype.map.call(rendered.querySelectorAll(".card-list-filter [data-status]"), function(button) {
        return cardListBindStatus(button, button.getAttribute("data-status"), renderedSelector);
    });
    var agentSelect = rendered.querySelector(".card-list-agent select");
    if (agentSelect) {
        cardListBindSelect(agentSelect, cardListAgentItems(columns), function(value) {
            filterCardsAgent = value;
            filterCards();
        });
    }
    var statusSelect = rendered.querySelector(".card-list-status select");
    if (statusSelect) {
        cardListBindSelect(statusSelect, [], function(value) {
            filterCardsConfig = value;
            filterCards();
        });
    }
    var jobSelect = rendered.querySelector(".card-list-job select");
    if (jobSelect) {
        cardListBindSelect(jobSelect, cardListJobItems(columns).sort(function(a, b) {
            return a.label < b.label ? -1 : a.label > b.label ? 1 : 0;
        }), function(value) {
            filterCardsJob = value;
            filterCards();
        });
    }
    var riskSelect = rendered.querySelector(".card-list-risk select");
    if (riskSelect) {
        cardListBindSelect(riskSelect, [], function(value) {
            filterCardsRisk = value;
            filterCards();
        });
    }
    var functionSelect = rendered.querySelector(".card-list-function select");
    if (functionSelect) {
        cardListBindSelect(functionSelect, cardListFunctionItems(columns), function(value) {
            filterCardsFunction = value;
            filterCards();
        });
    }
    if (rendered.matches(".job-list-toolbar")) {
        bindJobPicker(rendered.querySelector(".card-list-filter"), "Status", rendered.buttons, function(button) {
            return button.filterValue === filterCardsConfig;
        });
    }
    filterCardsToolbar = rendered;
    updateCardListToolbar();
});

$(function () {
    var cards = document.getElementById("cards") || document.getElementById("catalog-cards");
    if (!cards || !cards.parentNode) return;
    var toolbar = cards.parentNode.querySelector(".card-list-toolbar");
    if (!toolbar) return;
    if (!cardFoldItems(cards).length) return;

    var tools = toolbar.querySelector(".card-fold-tools");
    var button = tools.querySelector("button");
    button.addEventListener("click", function() {
        var items = cardFoldItems(cards).filter(function(item) {
            return item.visible;
        });
        if (!items.length || items.some(function(item) { return item.panel.classList.contains("collapsing"); })) {
            updateCardFoldTools();
            return;
        }
        var open = items.every(function(item) {
            return item.panel.classList.contains("show");
        });
        items.forEach(function(item) {
            var instance = Collapse.getOrCreateInstance(item.panel, { toggle: false });
            if (open) instance.hide();
            else instance.show();
        });
        updateCardFoldTools();
    });

    ["shown.bs.collapse", "hidden.bs.collapse"].forEach(function(name) {
        cards.addEventListener(name, updateCardFoldTools);
    });

    updateCardFoldTools();
});

$(function () {
    if (document.getElementById("crash-catalog") || document.querySelector("[data-catalog-editor]")) return;
    var key = "crashListReturn";
    var saved;
    try {
        saved = JSON.parse(sessionStorage.getItem(key));
        sessionStorage.removeItem(key);
    } catch (error) {
        return;
    }

    function remember(state) {
        try {
            sessionStorage.setItem(key, JSON.stringify(state));
        } catch (error) {
            // Storage can be disabled. Normal navigation still works.
        }
    }

    var editor = document.getElementById("editCrash");
    if (editor && saved && saved.editor === location.pathname) {
        var listURL = "/crashes/view" + (saved.page > 1 ? "?p=" + saved.page : "");
        document.querySelectorAll(".page-breadcrumb-parent, .form-actions a[href='/crashes/view']").forEach(function(link) {
            link.href = listURL;
            link.addEventListener("click", function() { remember(saved); });
        });
        editor.addEventListener("submit", function() { remember(saved); });
        return;
    }

    var toolbar = document.querySelector(".crash-list-toolbar");
    if (!toolbar) return;
    var cards = document.getElementById("cards");
    var search = toolbar.querySelector("input[type=search]");
    var page = Number(new URLSearchParams(location.search).get("p")) || 1;

    cards.addEventListener("click", function(event) {
        var link = event.target.closest("a.action.edit");
        if (!link || event.defaultPrevented || event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return;
        var panel = link.closest(".collapse");
        remember({
            editor: link.pathname,
            page: page,
            search: search.value,
            status: filterCardsConfig,
            job: filterCardsJob,
            risk: filterCardsRisk,
            fn: filterCardsFunction,
            panel: panel.id,
            top: panel.closest(".card").getBoundingClientRect().top
        });
    });

    if (!saved) return;
    // A successful POST redirects to the first page without a page number.
    if (!location.search && Number.isSafeInteger(saved.page) && saved.page > 1) {
        remember(saved);
        location.replace("/crashes/view?p=" + saved.page);
        return;
    }
    if (saved.page !== page) return;

    function restoreChoice(name, value) {
        var select = toolbar.querySelector(".card-list-" + name + " select");
        if (!select) return value;
        select.value = value;
        if (!select.value) select.value = "all";
        return select.value;
    }

    search.value = saved.search;
    filterCardsConfig = restoreChoice("status", saved.status);
    filterCardsJob = restoreChoice("job", saved.job);
    filterCardsRisk = restoreChoice("risk", saved.risk);
    filterCardsFunction = restoreChoice("function", saved.fn);
    filterCards();

    var panel = document.getElementById(saved.panel);
    if (!panel || !cards.contains(panel) || panel.closest(".d-none")) {
        search.focus();
        return;
    }
    var toggle = panel.closest(".card").querySelector(".card-toggle");
    function focusCard() {
        toggle.focus({ preventScroll: true });
        var top = Math.max(80, Math.min(saved.top, window.innerHeight - 120));
        window.scrollBy({ top: toggle.closest(".card").getBoundingClientRect().top - top, behavior: "instant" });
    }
    // Place the filtered cards immediately, then measure the expanded card before scrolling.
    if ($.fn.masonry) {
        $(cards).masonry({
            columnWidth: cards.querySelector(":scope > .col:not(.d-none)"),
            layoutInstant: true
        });
    }
    panel.addEventListener("shown.bs.collapse", function() {
        if ($.fn.masonry) $(cards).masonry("layout").masonry("option", { layoutInstant: false });
        requestAnimationFrame(focusCard);
    }, { once: true });
    Collapse.getOrCreateInstance(panel, { toggle: false }).show();
});

function initSecretToggles() {
    Array.prototype.forEach.call(document.querySelectorAll("[data-secret-toggle]"), function(button) {
        if (button.dataset.secretBound) return;
        var target = document.getElementById(button.getAttribute("data-secret-toggle"));
        if (!target || target.tagName !== "INPUT" || (target.type !== "password" && target.type !== "text")) return;
        button.dataset.secretBound = "1";
        var label = button.querySelector("[data-secret-label]") || button;
        var showIcon = button.querySelector("[data-secret-show]");
        var hideIcon = button.querySelector("[data-secret-hide]");
        button.addEventListener("click", function() {
            var show = target.type === "password";
            target.type = show ? "text" : "password";
            button.setAttribute("aria-pressed", String(show));
            label.textContent = show ? "Hide" : "Show";
            if (showIcon) showIcon.hidden = show;
            if (hideIcon) hideIcon.hidden = !show;
            button.setAttribute("aria-label", show ? "Hide API key" : "Show API key");
        });
    });
}

$(initSecretToggles);

function formatFileSize(bytes) {
    if (!(bytes >= 1024)) return String(bytes || 0) + " bytes";
    var units = ["KiB", "MiB", "GiB"];
    var value = bytes / 1024;
    var unit = 0;
    while (value >= 1024 && unit < units.length - 1) {
        value /= 1024;
        unit++;
    }
    return String(Math.round(value * 10) / 10) + " " + units[unit];
}

function initFileSummaries() {
    var warningSource = document.getElementById("tpl-file-selection-warning");
    var warningTemplate = warningSource && warningSource.content ? warningSource.content.firstElementChild : null;
    Array.prototype.forEach.call(document.querySelectorAll("[data-file-summary]"), function(input) {
        if (input.dataset.fileSummaryBound) return;
        var output = document.getElementById(input.getAttribute("data-file-summary"));
        if (!output) return;
        input.dataset.fileSummaryBound = "1";
        var max = Number(input.getAttribute("data-file-max") || 0);
        var suffixes = String(input.getAttribute("accept") || "").split(",").map(function(token) {
            return token.trim().toLowerCase();
        }).filter(function(token) {
            return /^\.[^.\s]+$/.test(token);
        });
        var problem = function(file) {
            var name = String(file.name).toLowerCase();
            if (file.size === 0) return "The file is empty.";
            if (max > 0 && file.size > max) return "Larger than the " + formatFileSize(max) + " limit.";
            if (suffixes.length && !suffixes.some(function(suffix) { return name.slice(-suffix.length) === suffix; })) {
                if (suffixes.indexOf(".zip") >= 0) return "This doesn't look like a ZIP file.";
                if (suffixes.indexOf(".json") >= 0) return "This doesn't look like a JSON export.";
                return "This doesn't match the accepted file types (" + suffixes.join(", ") + ").";
            }
            return "";
        };
        var update = function() {
            var file = input.files && input.files.length ? input.files[0] : null;
            if (!file) {
                output.textContent = "";
                output.classList.remove("is-warning");
                output.hidden = true;
                return;
            }
            var warning = problem(file);
            output.textContent = "Selected: " + file.name + " (" + formatFileSize(file.size) + ")";
            if (warning) {
                output.appendChild(document.createTextNode(" "));
                if (warningTemplate) {
                    var note = warningTemplate.cloneNode(true);
                    note.textContent = warning;
                    output.appendChild(note);
                } else {
                    output.appendChild(document.createTextNode(warning));
                }
            }
            output.classList.toggle("is-warning", !!warning);
            output.hidden = false;
        };
        input.addEventListener("change", update);
        update();
    });
}

$(initFileSummaries);

function initFileDrops() {
    Array.prototype.forEach.call(document.querySelectorAll("[data-file-drop]"), function(zone) {
        if (zone.dataset.fileDropBound) return;
        var input = document.getElementById(zone.getAttribute("data-file-drop"));
        if (!input || input.tagName !== "INPUT" || input.type !== "file" || !zone.contains(input)) return;
        var status = document.getElementById(zone.getAttribute("data-file-drop-status") || "");
        zone.dataset.fileDropBound = "1";
        var depth = 0;

        var hasFiles = function(e) {
            var types = e.dataTransfer && e.dataTransfer.types;
            return !!types && Array.prototype.indexOf.call(types, "Files") >= 0;
        };

        var show = function(text) {
            if (!status) return;
            status.textContent = text;
            status.hidden = !text;
        };

        var reset = function() {
            depth = 0;
            zone.classList.remove("is-dragover");
        };

        zone.addEventListener("dragenter", function(e) {
            if (!hasFiles(e)) return;
            e.preventDefault();
            if (input.disabled) {
                e.dataTransfer.dropEffect = "none";
                reset();
                return;
            }
            depth++;
            zone.classList.add("is-dragover");
        });

        zone.addEventListener("dragover", function(e) {
            if (!hasFiles(e)) return;
            e.preventDefault();
            if (input.disabled) {
                e.dataTransfer.dropEffect = "none";
                reset();
                return;
            }
            e.dataTransfer.dropEffect = "copy";
            zone.classList.add("is-dragover");
        });

        zone.addEventListener("dragleave", function() {
            depth = Math.max(0, depth - 1);
            if (!depth) zone.classList.remove("is-dragover");
        });

        zone.addEventListener("dragend", reset);

        zone.addEventListener("drop", function(e) {
            if (!hasFiles(e)) return;
            e.preventDefault();
            reset();
            if (input.disabled) return;
            var files = e.dataTransfer.files;
            if (files && files.length > 1) {
                show("Drop one file at a time. Your current selection was kept.");
                return;
            }
            var fallback = "Couldn't add the dropped file. Choose it with the file field instead; your current selection was kept.";
            if (!files || files.length !== 1 || typeof Event !== "function") {
                show(fallback);
                return;
            }
            var previous = input.files;
            var assigned = false;
            try {
                input.files = files;
                assigned = !!input.files && input.files.length === 1 && input.files[0].name === files[0].name && input.files[0].size === files[0].size;
            } catch (error) {
                assigned = false;
            }
            if (!assigned) {
                try {
                    if (previous && input.files !== previous) input.files = previous;
                } catch (error) {
                    assigned = false;
                }
                show(fallback);
                return;
            }
            show("");
            input.dispatchEvent(new Event("change", { bubbles: true }));
        });

        input.addEventListener("change", function() {
            show("");
        });
    });
}

$(initFileDrops);

function initValidationSummaries() {
    var summarySource = document.getElementById("tpl-form-validation-summary");
    var bodySource = document.getElementById("tpl-form-validation-body");
    var entrySource = document.getElementById("tpl-form-validation-entry");
    if (!summarySource || !summarySource.content || !summarySource.content.firstElementChild) return;
    if (!bodySource || !bodySource.content || !bodySource.content.querySelector(".form-validation-heading") || !bodySource.content.querySelector(".form-validation-list")) return;
    if (!entrySource || !entrySource.content || !entrySource.content.querySelector(".form-validation-link")) return;

    Array.prototype.forEach.call(document.querySelectorAll("form[data-validation-summary]"), function(form) {
        if (form.dataset.validationSummaryBound) return;
        form.dataset.validationSummaryBound = "1";

        var summary = summarySource.content.firstElementChild.cloneNode(true);
        summary.hidden = true;
        var anchor = form.id === "login" ? form.querySelector(":scope > .login-field") : null;
        form.insertBefore(summary, anchor || form.firstElementChild);

        var owned = [];
        var attempted = false;
        var queued = false;
        var signature = "";

        var fieldLabel = function(control) {
            var label = "";
            if (control.labels && control.labels.length) {
                var copy = control.labels[0].cloneNode(true);
                Array.prototype.forEach.call(copy.querySelectorAll(".form-required-marker, .form-optional-marker"), function(marker) {
                    marker.remove();
                });
                label = copy.textContent;
            }
            return String(label).replace(/\s+/g, " ").trim() || control.name || control.id || "Field";
        };

        var release = function(entry) {
            if (entry.previous === null) entry.control.removeAttribute("aria-invalid");
            else entry.control.setAttribute("aria-invalid", entry.previous);
        };

        var mark = function(controls) {
            owned = owned.filter(function(entry) {
                if (controls.indexOf(entry.control) >= 0) return true;
                release(entry);
                return false;
            });
            controls.forEach(function(control) {
                var known = owned.some(function(entry) { return entry.control === control; });
                if (!known && control.getAttribute("aria-invalid") !== "true") {
                    owned.push({ control: control, previous: control.getAttribute("aria-invalid") });
                }
                if (owned.some(function(entry) { return entry.control === control; })) control.setAttribute("aria-invalid", "true");
            });
        };

        var render = function() {
            var controls = Array.prototype.filter.call(form.elements, function(control) {
                return control.willValidate && !control.validity.valid;
            });
            mark(controls);
            var items = controls.map(function(control) {
                return { control: control, label: fieldLabel(control), message: String(control.validationMessage || "") };
            });
            var next = items.map(function(item) {
                return Array.prototype.indexOf.call(form.elements, item.control) + "\u0000" + item.label + "\u0000" + item.message;
            }).join("\u0001");
            if (next === signature) return items.length;
            signature = next;
            summary.textContent = "";
            if (!items.length) {
                summary.hidden = true;
                return 0;
            }
            var body = bodySource.content.cloneNode(true);
            body.querySelector(".form-validation-heading").textContent = items.length === 1 ? "1 field needs attention" : items.length + " fields need attention";
            var list = body.querySelector(".form-validation-list");
            items.forEach(function(item) {
                var entry = entrySource.content.firstElementChild.cloneNode(true);
                var link = entry.querySelector(".form-validation-link");
                link.textContent = item.message ? item.label + ": " + item.message : item.label;
                link.addEventListener("click", function() {
                    if (!item.control.isConnected) return;
                    item.control.scrollIntoView({ block: "center" });
                    item.control.focus({ preventScroll: true });
                });
                list.appendChild(entry);
            });
            summary.appendChild(body);
            summary.hidden = false;
            return items.length;
        };

        var clear = function() {
            attempted = false;
            owned.forEach(release);
            owned = [];
            signature = "";
            summary.textContent = "";
            summary.hidden = true;
        };

        form.addEventListener("invalid", function(e) {
            e.preventDefault();
            attempted = true;
            if (queued) return;
            queued = true;
            setTimeout(function() {
                queued = false;
                if (render()) summary.focus();
            }, 0);
        }, true);

        var update = function() {
            if (attempted) render();
        };
        form.addEventListener("input", update);
        form.addEventListener("change", update);
        form.addEventListener("submit", clear);
        if (form.classList.contains("agent")) {
            form.addEventListener("submit", function() {
                var port = form.elements.port;
                // The server binds a decimal integer, even if the browser accepts exponent notation.
                port.value = String(port.valueAsNumber);
            }, true);
        }
    });
}

$(initValidationSummaries);

function initSettingsPasswordClear() {
    var toggle = document.getElementById("clear_password");
    var password = document.getElementById("smtp_password");
    var help = document.getElementById("password_help");
    if (!toggle || !password || !help || toggle.type !== "checkbox" || toggle.dataset.passwordClearBound) return;
    toggle.dataset.passwordClearBound = "1";
    var disabled = password.disabled;
    var text = help.textContent;

    var sync = function() {
        if (toggle.checked) {
            password.value = "";
            password.disabled = true;
            help.textContent = "The saved password will be removed when you save settings.";
        } else {
            password.disabled = disabled;
            help.textContent = text;
        }
    };

    toggle.addEventListener("change", sync);
    if (toggle.form) {
        toggle.form.addEventListener("reset", function() {
            setTimeout(sync, 0);
        });
    }
    sync();
}

$(initSettingsPasswordClear);

function initCrashRiskPreview() {
    var form = document.getElementById("editCrash");
    var input = document.getElementById("bugID");
    var preview = document.getElementById("bugIDRisk");
    if (!form || !input || !preview || !form.contains(input) || !form.contains(preview) || preview.dataset.riskPreviewBound) return;
    preview.dataset.riskPreviewBound = "1";
    var text = preview.querySelector(".crash-risk-preview-text") || preview;
    var labels = { high: "High", medium: "Medium", low: "Low", none: "None" };

    input.addEventListener("input", function() {
        var match = /\w{2,3}(R|W|E)\W?/.exec(String(input.value));
        var risk = match ? { R: "low", W: "medium", E: "high" }[match[1]] : "none";
        preview.classList.remove("is-high", "is-medium", "is-low", "is-none", "is-na");
        preview.classList.add("is-" + risk);
        text.textContent = "Risk preview: " + labels[risk] + " (unsaved)";
    });
}

$(initCrashRiskPreview);

var plotDataLimit = 48*1024*1024;
var plotDataMaxRows = 500000;
var plotDataColumns = [0, 1, 2, 3, 4, 5, 7, 8, 9, 10];
var plotDataRequests = {};
var plotSvgNamespace = "http://www.w3.org/2000/svg";
var plotCharts = {
    "exec_speed.png": { height: 230, integer: false, series: [["Exec speed", 10, 1]] },
    "high_freq.png": { height: 300, integer: true, series: [["Total paths", 3, 2], ["Current path", 2, 3], ["Pending paths", 4, 1], ["Pending favorites", 5, 4], ["Cycles done", 1, 5]] },
    "low_freq.png": { height: 230, integer: true, series: [["Unique crashes", 7, 4], ["Unique hangs", 8, 5], ["Levels", 9, 1]] }
};

function plotDataLimitError(limit) {
    var error = new Error("Plot data exceeds the chart limit.");
    error.plotDataLimit = limit;
    return error;
}

function plotDataText(response) {
    var length = Number(response.headers.get("Content-Length"));
    if (length > plotDataLimit) throw plotDataLimitError("bytes");
    if (!response.body || typeof response.body.getReader !== "function" || typeof TextDecoder !== "function") {
        return response.text().then(function(text) {
            if (text.length > plotDataLimit) throw plotDataLimitError("bytes");
            return text;
        });
    }
    var reader = response.body.getReader();
    var decoder = new TextDecoder("utf-8", { fatal: true });
    var size = 0;
    var parts = [];
    var read = function() {
        return reader.read().then(function(result) {
            if (result.done) {
                parts.push(decoder.decode());
                return parts.join("");
            }
            size += result.value.byteLength;
            if (size > plotDataLimit) {
                reader.cancel();
                throw plotDataLimitError("bytes");
            }
            parts.push(decoder.decode(result.value, { stream: true }));
            return read();
        });
    };
    return read();
}

function plotDataParse(text) {
    if (/^\s*</.test(text)) throw new Error("Plot data is not CSV.");
    var lines = text.split(/\r\n|\r|\n/);
    var rows = [];
    for (var i = 0; i < lines.length; i++) {
        var line = lines[i].trim();
        if (!line || line.charAt(0) === "#") continue;
        var cells = line.split(",");
        if (cells.length < 11) throw new Error("Plot data has too few columns.");
        var row = [];
        for (var j = 0; j < plotDataColumns.length; j++) {
            var column = plotDataColumns[j];
            var cell = cells[column].trim();
            if (!/^\d+(?:\.\d+)?$/.test(cell)) throw new Error("Plot data has an invalid value.");
            var value = Number(cell);
            if (!isFinite(value) || value < 0) throw new Error("Plot data has an invalid value.");
            row[column] = value;
        }
        if (rows.length && row[0] < rows[rows.length - 1][0]) throw new Error("Plot data time is out of order.");
        if (rows.length >= plotDataMaxRows) throw plotDataLimitError("rows");
        rows.push(row);
    }
    if (!rows.length) throw new Error("Plot data is empty.");
    return rows;
}

function plotDataLoad(url) {
    if (!Object.prototype.hasOwnProperty.call(plotDataRequests, url)) {
        plotDataRequests[url] = fetch(url, { method: "GET", cache: "no-store", credentials: "same-origin" }).then(function(response) {
            var type = response.headers.get("Content-Type") || "";
            if (!response.ok || response.redirected || /html/i.test(type)) throw new Error("Plot data is unavailable.");
            return plotDataText(response);
        }).then(plotDataParse);
    }
    return plotDataRequests[url];
}

function plotSvg(parent, name, attributes) {
    var element = document.createElementNS(plotSvgNamespace, name);
    Object.keys(attributes || {}).forEach(function(key) {
        element.setAttribute(key, String(attributes[key]));
    });
    if (parent) parent.appendChild(element);
    return element;
}

function plotStep(raw, integer) {
    var power = Math.pow(10, Math.floor(Math.log(raw) / Math.LN10));
    var factors = integer ? [1, 2, 5, 10] : [1, 2, 2.5, 5, 10];
    for (var i = 0; i < factors.length; i++) {
        var step = factors[i] * power;
        if (step >= raw * (1 - 1e-9)) return integer ? Math.max(1, step) : step;
    }
    return 10 * power;
}

function plotTimeStep(span, intervals) {
    var target = span / intervals;
    var steps = [1, 2, 5, 10, 15, 30, 60, 120, 300, 600, 900, 1800, 3600, 7200, 10800, 21600, 43200, 86400];
    for (var i = 0; i < steps.length; i++) {
        if (steps[i] >= target) return steps[i];
    }
    return 86400 * plotStep(target / 86400, true);
}

function plotNumber(value) {
    var abs = Math.abs(value);
    var units = [[1e9, "G"], [1e6, "M"], [1e3, "k"]];
    for (var i = 0; i < units.length; i++) {
        if (abs >= units[i][0]) return String(Number((value / units[i][0]).toFixed(1))) + units[i][1];
    }
    return String(Number(value.toFixed(abs < 10 ? 2 : 1)));
}

function plotValue(value) {
    return value.toLocaleString(undefined, { maximumFractionDigits: 2 });
}

function plotDuration(seconds) {
    seconds = Math.round(seconds);
    if (seconds < 60) return seconds + "s";
    var days = Math.floor(seconds / 86400);
    var hours = Math.floor(seconds % 86400 / 3600);
    var minutes = Math.floor(seconds % 3600 / 60);
    if (days) return days + "d" + (hours ? " " + hours + "h" : "");
    if (hours) return hours + "h" + (minutes ? " " + minutes + "m" : "");
    return minutes + "m" + (seconds % 60 ? " " + seconds % 60 + "s" : "");
}

function plotSample(rows, column, x) {
    var picked = [];
    var bucket = null;
    var flush = function() {
        if (!bucket) return;
        [bucket.first, bucket.min, bucket.max, bucket.last].sort(function(a, b) {
            return a - b;
        }).forEach(function(i) {
            if (picked[picked.length - 1] !== i) picked.push(i);
        });
    };
    rows.forEach(function(row, i) {
        var px = Math.round(x(row[0]));
        if (!bucket || bucket.px !== px) {
            flush();
            bucket = { px: px, first: i, min: i, max: i, last: i };
            return;
        }
        if (row[column] < rows[bucket.min][column]) bucket.min = i;
        if (row[column] > rows[bucket.max][column]) bucket.max = i;
        bucket.last = i;
    });
    flush();
    return picked;
}

function plotGraphic(definition, rows, stats, id, title, width, height) {
    var left = 64;
    var right = 20;
    var top = 12;
    var bottom = 58;
    var plotWidth = width - left - right;
    var plotHeight = height - top - bottom;
    var first = rows[0][0];
    var last = rows[rows.length - 1][0];
    var span = last - first;
    var max = Math.max.apply(null, stats.map(function(series) { return series.max; }));
    var step = plotStep((max || 1) / 4, definition.integer);
    var yMax = Math.max(step, Math.ceil(max / step) * step);
    if (!isFinite(step) || step <= 0 || !isFinite(yMax) || yMax <= 0) throw new Error("Plot data has an invalid scale.");
    var x = function(time) {
        return left + (span > 0 ? (time - first) / span * plotWidth : plotWidth / 2);
    };
    var y = function(value) {
        return top + plotHeight - value / yMax * plotHeight;
    };
    var format = function(value) {
        return value.toFixed(1);
    };

    var svg = plotSvg(null, "svg", {
        viewBox: "0 0 " + width + " " + height,
        class: "plot-chart-svg",
        role: "img",
        focusable: "false",
        "aria-labelledby": id + "-title",
        "aria-describedby": id + "-desc"
    });
    plotSvg(svg, "title", { id: id + "-title" }).textContent = title;
    plotSvg(svg, "desc", { id: id + "-desc" }).textContent = title + ": " + stats.map(function(series) {
        return series.name.toLowerCase();
    }).join(", ") + " over relative time from " + plotDuration(first) + " to " + plotDuration(last) + ", " + rows.length + (rows.length === 1 ? " row" : " rows") + " of plot data. Last values: " + stats.map(function(series) {
        return series.name + " " + plotValue(series.last);
    }).join(", ") + ".";

    var grid = plotSvg(svg, "g", { class: "plot-chart-grid", "aria-hidden": "true" });
    var axes = plotSvg(svg, "g", { class: "plot-chart-axes", "aria-hidden": "true" });
    for (var i = 0; i * step <= yMax * (1 + 1e-9); i++) {
        var value = Number((i * step).toPrecision(12));
        var py = format(y(value));
        plotSvg(grid, "line", { x1: left, x2: width - right, y1: py, y2: py });
        plotSvg(axes, "text", { x: left - 8, y: py, dy: "0.35em", "text-anchor": "end", class: "plot-chart-tick" }).textContent = plotNumber(value);
    }

    var ticks = [];
    if (span > 0) {
        var timeStep = plotTimeStep(span, Math.max(2, Math.min(5, Math.floor(plotWidth / 72))));
        for (var time = Math.ceil(first / timeStep) * timeStep, count = 0; time <= last && count < 20; time += timeStep, count++) {
            ticks.push(time);
        }
    }
    if (!ticks.length) ticks = span > 0 ? [first, last] : [first];
    ticks.forEach(function(time) {
        var px = x(time);
        plotSvg(grid, "line", { x1: format(px), x2: format(px), y1: top, y2: top + plotHeight });
        plotSvg(axes, "text", {
            x: format(px),
            y: top + plotHeight + 20,
            "text-anchor": px < left + 24 ? "start" : px > width - right - 24 ? "end" : "middle",
            class: "plot-chart-tick"
        }).textContent = plotDuration(time);
    });
    plotSvg(axes, "text", { x: format(left + plotWidth / 2), y: height - 8, "text-anchor": "middle", class: "plot-chart-axis-label" }).textContent = "Relative time";
    plotSvg(axes, "line", { x1: left, x2: left, y1: top, y2: top + plotHeight, class: "plot-chart-axis" });
    plotSvg(axes, "line", { x1: left, x2: width - right, y1: top + plotHeight, y2: top + plotHeight, class: "plot-chart-axis" });

    var layer = plotSvg(svg, "g", { "aria-hidden": "true" });
    stats.forEach(function(entry, index) {
        var group = plotSvg(layer, "g", { class: "plot-series-" + entry.color });
        if (rows.length === 1) {
            plotSvg(group, "circle", { class: "plot-chart-point", cx: format(x(first)), cy: format(y(entry.last)), r: 4 });
            return;
        }
        // Reuse the samples from the original 1000-unit chart when the viewport changes.
        if (!entry.samples) entry.samples = plotSample(rows, entry.column, x);
        var points = entry.samples.map(function(i) {
            return format(x(rows[i][0])) + "," + format(y(rows[i][entry.column]));
        }).join("L");
        if (index === 0) {
            plotSvg(group, "path", { class: "plot-chart-area", d: "M" + format(x(first)) + "," + format(y(0)) + "L" + points + "L" + format(x(last)) + "," + format(y(0)) + "Z" });
        }
        plotSvg(group, "path", { class: "plot-chart-line", d: "M" + points, "vector-effect": "non-scaling-stroke" });
    });
    return svg;
}

function plotChart(definition, rows, id, title) {
    var template = function(templateId) {
        var source = document.getElementById(templateId);
        return source && source.content ? source.content.firstElementChild : null;
    };
    var chartSource = template("tpl-plot-chart");
    var legendSource = template("tpl-plot-chart-legend-entry");
    var rowSource = template("tpl-plot-chart-row");
    if (!chartSource || !legendSource || !rowSource) throw new Error("Plot chart templates are unavailable.");
    var stats = definition.series.map(function(series) {
        var column = series[1];
        var max = 0;
        rows.forEach(function(row) {
            if (row[column] > max) max = row[column];
        });
        return { name: series[0], column: column, color: series[2], first: rows[0][column], max: max, last: rows[rows.length - 1][column] };
    });
    var container = chartSource.cloneNode(true);
    var viewport = container.querySelector(".plot-chart-viewport");
    viewport.setAttribute("aria-label", title + " chart");
    viewport.style.setProperty("--plot-height", definition.height + "px");
    var draw = function(width, height) {
        viewport.replaceChildren(plotGraphic(definition, rows, stats, id, title, width, height));
    };
    draw(1000, definition.height);
    new ResizeObserver(function() {
        if (viewport.clientWidth && viewport.clientHeight) draw(viewport.clientWidth, viewport.clientHeight);
    }).observe(viewport);

    var legend = container.querySelector(".plot-chart-legend");
    legend.setAttribute("aria-label", title + " legend");
    stats.forEach(function(entry) {
        var item = legendSource.cloneNode(true);
        item.querySelector(".plot-chart-swatch").classList.add("plot-series-" + entry.color);
        item.appendChild(document.createTextNode(entry.name));
        legend.appendChild(item);
    });

    container.querySelector(".plot-chart-table caption").textContent = title + " values";
    var body = container.querySelector(".plot-chart-table tbody");
    stats.forEach(function(entry) {
        var row = rowSource.cloneNode(true);
        row.querySelector("th").textContent = entry.name;
        var cells = row.querySelectorAll("td");
        [entry.first, entry.max, entry.last].forEach(function(value, index) {
            cells[index].textContent = plotValue(value);
        });
        body.appendChild(row);
    });
    return container;
}

function bindPlotPreview(figure, container, title) {
    var dialog = document.getElementById("plot-preview");
    var expand = figure.querySelector(".plot-expand");
    var viewport = container.querySelector(".plot-chart-viewport");
    var legend = container.querySelector(".plot-chart-legend");
    expand.hidden = false;
    expand.setAttribute("aria-label", "Enlarge chart: " + title);
    expand.addEventListener("click", function() {
        dialog.querySelector("h2").textContent = title;
        container.style.minHeight = container.offsetHeight + "px";
        dialog.append(viewport, legend);
        dialog.addEventListener("close", function() {
            container.prepend(viewport, legend);
            container.style.minHeight = "";
            expand.focus({ preventScroll: true });
        }, { once: true });
        dialog.showModal();
    });
}

function initPlotRefresh() {
    var plots = document.getElementById("plots");
    if (!plots || plots.dataset.plotRefreshBound) return;
    plots.dataset.plotRefreshBound = "1";

    var button = document.getElementById("plot-refresh");
    var status = document.getElementById("plot-refresh-status");
    var refreshLabel = button.querySelector(".plot-refresh-label");
    var busy = false;
    var reloadReady = false;
    var outdated = plots.querySelector("figure") ? " Displayed plots may be out of date." : "";
    var template = function(id) {
        var source = document.getElementById(id);
        return source && source.content ? source.content.firstElementChild : null;
    };
    var crumbSource = template("tpl-plot-breadcrumb-job");
    var headingSource = document.getElementById("tpl-plot-figure-heading");
    var errorSource = template("tpl-plot-image-error");
    var noteSource = template("tpl-plot-chart-note");
    var figureTemplates = !!(headingSource && headingSource.content && headingSource.content.querySelector(".plot-figure-title") && headingSource.content.querySelector(".plot-figure-description") && errorSource && noteSource);

    var plotPath = /^\/job\/[^/]+\/plot$/.test(window.location.pathname) ? window.location.pathname : "";
    var plotFids = typeof URLSearchParams === "function" ? new URLSearchParams(window.location.search).getAll("fid") : [];
    var currentFID = plotFids.length === 1 && /^[1-9]\d*$/.test(plotFids[0]) ? Number(plotFids[0]) : 0;
    var viewHref = plotPath ? plotPath.replace(/\/plot$/, "/view") + (Number.isSafeInteger(currentFID) && currentFID > 0 ? "?fid=" + currentFID : "") : "";

    var group = document.querySelector(".plot-toolbar .plot-instance");
    var select = group && group.querySelector("select");

    var current = document.querySelector(".page-breadcrumbs .page-breadcrumb-current");
    var crumbLink;
    if (viewHref && crumbSource && current) {
        var crumb = crumbSource.cloneNode(true);
        crumbLink = crumb.querySelector(".page-breadcrumb-job");
        crumbLink.setAttribute("href", viewHref);
        crumbLink.textContent = "Job view";
        current.before(crumb);
    }

    if (plotPath && Number.isSafeInteger(currentFID) && currentFID > 0 && select && typeof fetch === "function" && typeof URL === "function") {
        var jobPath = plotPath.replace(/\/plot$/, "");
        fetch(jobPath + "/export", { method: "GET", cache: "no-store", credentials: "same-origin", headers: { Accept: "application/json" } }).then(function(response) {
            var type = response.headers.get("Content-Type") || "";
            if (!response.ok || response.redirected || !/^application\/json\b/i.test(type)) throw new Error("Job configuration is unavailable.");
            return response.json();
        }).then(function(data) {
            if (data === null || typeof data !== "object" || Array.isArray(data)) return;
            if (typeof data.cores !== "number" || !Number.isSafeInteger(data.cores) || data.cores < 1 || data.cores > 4096) return;
            if (typeof data.banner !== "string" || typeof data.name !== "string") return;
            if (!select.isConnected || select.options.length) return;
            var banner = data.banner.replace(/\s+/g, " ").trim();
            var name = data.name.replace(/\s+/g, " ").trim();

            if (name && crumbLink) crumbLink.textContent = name;

            var option = function(fid) {
                var item = new Option((banner || "Instance ") + fid, String(fid));
                if (fid === currentFID) {
                    item.selected = true;
                    item.defaultSelected = true;
                }
                select.appendChild(item);
            };
            for (var fid = 1; fid <= data.cores; fid++) option(fid);
            if (currentFID > data.cores) option(currentFID);
            select.addEventListener("change", function() {
                var value = String(select.value);
                if (!/^[1-9]\d*$/.test(value) || !Number.isSafeInteger(Number(value)) || Number(value) === currentFID) return;
                var target = new URL(window.location.href);
                target.searchParams.set("fid", value);
                window.location.assign(target.pathname + target.search);
            });
            group.hidden = false;
        }).catch(function() {});
    }

    Array.prototype.forEach.call(figureTemplates ? plots.querySelectorAll(".plot-figure img") : [], function(image, index) {
        var figure = image.closest(".plot-figure");
        var plotLabels = {
            "exec_speed.png": ["Exec speed", "Executions per second over time"],
            "high_freq.png": ["Paths and cycles", "Total, current and pending paths, pending favorites and completed cycles"],
            "low_freq.png": ["Crashes, hangs and levels", "Unique crashes, unique hangs and path depth"]
        };
        var plotName = "";
        var plotUrl = null;
        try {
            plotUrl = new URL(image.getAttribute("src") || "", window.location.href);
            plotName = plotUrl.pathname.split("/").pop();
        } catch (error) {
            plotUrl = null;
            plotName = "";
        }
        var plotLabel = Object.prototype.hasOwnProperty.call(plotLabels, plotName)
            ? plotLabels[plotName]
            : ["Fuzzing plot", "Generated fuzzing statistics over time"];
        var plotHeading = headingSource.content.cloneNode(true);
        plotHeading.querySelector(".plot-figure-title").textContent = plotLabel[0];
        plotHeading.querySelector(".plot-figure-description").textContent = plotLabel[1];
        image.parentNode.insertBefore(plotHeading, image);
        image.alt = plotLabel[0];
        var open = figure.querySelector("figcaption a");
        if (open) open.setAttribute("aria-label", "Open image: " + plotLabel[0]);
        var message = errorSource.cloneNode(true);
        message.hidden = true;
        var caption = figure.querySelector("figcaption");
        figure.insertBefore(message, caption && caption.parentNode === figure ? caption : null);
        var rendered = false;
        var failed = function() {
            if (rendered) return;
            image.hidden = true;
            message.hidden = false;
            message.textContent = "This plot image couldn't be loaded. Use Open image to view it directly.";
        };
        var loaded = function() {
            if (rendered) return;
            message.hidden = true;
            message.textContent = "";
            image.hidden = false;
        };
        image.addEventListener("error", failed);
        image.addEventListener("load", loaded);
        if (image.complete) {
            if (image.naturalWidth > 0) loaded();
            else failed();
        }

        var chart = Object.prototype.hasOwnProperty.call(plotCharts, plotName) ? plotCharts[plotName] : null;
        if (!chart || !plotUrl || plotUrl.origin !== window.location.origin || plotUrl.pathname.indexOf("/plots/") !== 0) return;
        if (typeof fetch !== "function" || typeof Promise !== "function") return;
        plotDataLoad(plotUrl.origin + plotUrl.pathname.replace(/[^/]*$/, "plot_data")).then(function(rows) {
            var element = plotChart(chart, rows, "plot-chart-" + index, plotLabel[0]);
            figure.insertBefore(element, message);
            bindPlotPreview(figure, element, plotLabel[0]);
            rendered = true;
            image.hidden = true;
            message.hidden = true;
            message.textContent = "";
        }).catch(function(error) {
            if (rendered) return;
            var limit = error && (error.plotDataLimit === "rows" || error.plotDataLimit === "bytes") ? error.plotDataLimit : "";
            var note = noteSource.cloneNode(true);
            if (limit) {
                var limitText = limit === "rows" ? plotDataMaxRows.toLocaleString("en-US") + " rows" : plotDataLimit / (1024*1024) + " MiB";
                note.textContent = "Chart data exceeds the interactive chart limit of " + limitText + ". Showing the generated image when available.";
            }
            figure.insertBefore(note, caption && caption.parentNode === figure ? caption : null);
        });
    });

    var show = function(text, state) {
        if (!status) return;
        status.textContent = text;
        status.classList.toggle("is-error", state === "error");
        status.classList.toggle("is-info", state === "info");
        status.hidden = false;
    };

    var refresh = function(manual) {
        if (busy) return;
        busy = true;
        reloadReady = false;
        if (manual && status) {
            status.hidden = true;
            status.textContent = "";
        }
        button.disabled = true;
        refreshLabel.textContent = "Refreshing…";
        button.setAttribute("aria-busy", "true");
        $.ajax({
            url: window.location.href,
            method: "POST"
        }).done(function(data) {
            var json = data !== null && typeof data === "object" && typeof data.alert === "string";
            if (json && data.context === "success" && data.state === "ready") {
                reloadReady = true;
                show("New plot data is available. This page will reload automatically.", "");
                if (manual) location.reload();
            } else if (json && (data.state === "save_failed" || data.state === "render_failed")) {
                var heading = data.state === "save_failed" ? "Can't save plot data" : "Can't generate plots";
                show(heading + ". " + data.alert + outdated, "error");
            } else if (json && (data.context === "info" || data.context === "danger")) {
                show(data.alert + outdated, data.context === "info" ? "info" : "error");
            } else {
                show("The server returned an unexpected response while refreshing plot data." + outdated, "error");
            }
        }).fail(function(jqXHR) {
            var json = jqXHR && jqXHR.responseJSON;
            if (json && typeof json.alert === "string") {
                show(json.alert + outdated, "error");
            } else if (jqXHR && jqXHR.status === 401) {
                show("You are not logged in. Please log in and try again." + outdated, "error");
            } else {
                show("Unable to refresh plot data. Check your connection and try again." + outdated, "error");
            }
        }).always(function() {
            busy = false;
            button.disabled = false;
            refreshLabel.textContent = "Refresh plot data";
            button.removeAttribute("aria-busy");
        });
    };

    button.addEventListener("click", function() {
        refresh(true);
    });
    setInterval(function() {
        refresh(false);
    }, 1000*30);
    setInterval(function() {
        if (reloadReady) location.reload();
    }, 1000*100);
}

$(function () {
    var cards = document.getElementById("cards");
    if (!cards) return;
    cards.addEventListener("job-list-status-change", function (event) {
        var search = document.getElementById("search");
        if (filterCardsConfig === "all" && !(search && search.value.trim())) {
            updateCardListToolbar();
            return;
        }

        var hadFocus = event.target.contains(document.activeElement);
        filterCards();
        if (hadFocus && event.target.closest(".d-none")) {
            var target = filterCardsConfig === "all" ? search : filterCardsToolbar.querySelector(".job-filter-trigger");
            target.focus();
        }
    });
});

$(function () {
    var toolbar = document.querySelector(".job-list-toolbar");
    if (!toolbar || !toolbar.querySelector(".job-filter")) return;

    var select = toolbar.querySelector(".card-list-agent select");
    var columns = document.querySelectorAll("#cards > .col");
    var counts = new Map([["all", columns.length]]);
    columns.forEach(function(column) {
        var id = cardListAgent(column);
        counts.set(id, (counts.get(id) || 0) + 1);
    });

    var buttons = Array.from(select.options, function(option) {
        var button = document.createElement("button");
        button.type = "button";
        button.className = "btn btn-outline theme-secondary";
        button.value = option.value;
        var label = document.createElement("span");
        label.className = "card-list-filter-label";
        label.textContent = option.text;
        var count = document.createElement("span");
        count.className = "card-list-filter-count";
        var total = counts.get(option.value);
        count.textContent = total + (total === 1 ? " job" : " jobs");
        button.append(label, count);
        button.addEventListener("click", function() {
            filterCardsAgent = button.value;
            filterCards();
        });
        return button;
    });
    bindJobPicker(select.closest(".card-list-selects"), "Agent", buttons, function(button) {
        return button.value === filterCardsAgent;
    });
});

$(function () {
    var dialog = document.getElementById("job-config-dialog");
    if (!dialog || typeof dialog.showModal !== "function") return;
    var title = document.getElementById("job-config-title");
    var body = dialog.querySelector(".job-config-body");
    var values = body.querySelector(".job-config-values") || body;
    var statusBadge = dialog.querySelector(".job-config-heading .job-state");
    var running = dialog.querySelector(".job-config-running");
    var progress = dialog.querySelector(".job-config-progress");
    var instances = dialog.querySelector(".job-config-status .instance-progress");
    var instanceTemplate = document.getElementById("tpl-job-config-instance");
    var close = dialog.querySelector(".job-config-close");
    var agent = dialog.querySelector(".job-config-agent");
    var job = dialog.querySelector(".job-config-job");
    var edit = dialog.querySelector(".job-config-edit");
    var trigger = null;
    var source = null;
    var observer = null;

    var syncEdit = function() {
        if (!edit) return false;
        var href = source && source.isConnected ? source.getAttribute("href") : "";
        // An offline job may still be editable through the summary.
        var available = !!href && !source.classList.contains("disabled") && !source.hasAttribute("disabled") && source.getAttribute("aria-disabled") !== "true";
        if (!available && document.activeElement === edit) close.focus();
        if (available) edit.setAttribute("href", href);
        else edit.removeAttribute("href");
        edit.hidden = !available;
        return available;
    };

    var syncStatus = function(card) {
        if (!statusBadge || !running || !progress || !instances || !instanceTemplate) return;
        var badge = card.querySelector(".job-state");
        var count = card.querySelector(".job-running");
        var message = card.querySelector(".job-progress");
        statusBadge.textContent = badge.textContent;
        statusBadge.dataset.state = badge.dataset.state;
        running.textContent = count.textContent;
        running.classList.toggle("is-stale", count.classList.contains("is-stale"));
        progress.textContent = message.textContent;
        progress.hidden = !progress.textContent;
        var tiles = Array.from(card.querySelectorAll(".instance-progress .instance-indicator"), function(indicator) {
            var tile = instanceTemplate.content.firstElementChild.cloneNode(true);
            var detail = indicator.getAttribute("aria-label").replace(/; (?:click to restart|restart unavailable)$/, "");
            tile.prepend(indicator.querySelector(".instance-label").cloneNode(true));
            tile.lastElementChild.textContent = detail;
            tile.title = detail;
            Array.from(indicator.classList).forEach(function(name) {
                if (name.startsWith("state-") || name === "is-stale") tile.classList.add(name);
            });
            return tile;
        });
        instances.replaceChildren(...tiles);
        instances.hidden = !tiles.length;
    };

    if (edit) {
        edit.addEventListener("click", function(e) {
            if (!syncEdit()) e.preventDefault();
        });
    }

    document.querySelectorAll(".card.job .job-config").forEach(function(button) {
        button.addEventListener("click", function() {
            var card = button.closest(".card.job");
            var template = card ? card.querySelector("template.job-config-template") : null;
            if (!template || dialog.open) return;
            title.textContent = template.getAttribute("data-name") || "";
            if (agent) agent.textContent = template.getAttribute("data-agent") || "—";
            if (job) job.textContent = "Job #" + (template.getAttribute("data-job-id") || "");
            values.replaceChildren(template.content.cloneNode(true));
            body.scrollTop = 0;
            source = card.querySelector(".card-actions a.action.edit");
            var sync = function() {
                syncEdit();
                syncStatus(card);
            };
            if (typeof MutationObserver === "function") {
                observer = new MutationObserver(sync);
                if (source && edit) {
                    observer.observe(source, { attributes: true, attributeFilter: ["class", "href", "disabled", "aria-disabled"] });
                }
                card.querySelectorAll(".job-state, .job-running, .job-progress, .instance-progress").forEach(function(status) {
                    observer.observe(status, { childList: true, subtree: true, attributes: true, attributeFilter: ["class", "data-state"] });
                });
            }
            sync();
            trigger = button;
            dialog.showModal();
            dialog.scrollTop = 0;
            if (dialog.scrollHeight <= dialog.clientHeight) close.focus();
        });
    });

    close.addEventListener("click", function() {
        dialog.close();
    });

    dialog.addEventListener("click", function(e) {
        if (e.target === dialog) dialog.close();
    });

    dialog.addEventListener("close", function() {
        var target = source && source.getClientRects().length ? source : trigger;
        trigger = null;
        if (observer) observer.disconnect();
        observer = null;
        source = null;
        if (agent) agent.textContent = "";
        if (job) job.textContent = "";
        syncEdit();
        if (target && target.isConnected && !target.getClientRects().length) {
            var more = target.closest(".card-actions-more");
            target = more ? more.querySelector('[data-bs-toggle="menu"]') : null;
        }
        if (target && target.isConnected && target.getClientRects().length) target.focus();
    });
});
