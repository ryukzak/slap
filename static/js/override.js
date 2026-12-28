function toggleAccordion(header) {
  const content = header.nextElementSibling;
  if (!content || !content.classList.contains("accordion-content")) {
    return;
  }

  const icon = header.querySelector(".accordion-icon");

  if (content.style.display === "none") {
    content.style.display = "block";
    if (icon) icon.textContent = "-";
  } else {
    content.style.display = "none";
    if (icon) icon.textContent = "+";
  }
}

function normalizeTheme(theme) {
  if (theme === "light" || theme === "dark") return theme;
  return null;
}

function storedTheme() {
  try {
    return normalizeTheme(localStorage.getItem("slap-theme"));
  } catch (e) {
    return null;
  }
}

function preferredTheme() {
  var stored = storedTheme();
  if (stored) return stored;
  if (window.matchMedia && window.matchMedia("(prefers-color-scheme: dark)").matches) {
    return "dark";
  }
  return "light";
}

function currentTheme() {
  return normalizeTheme(document.documentElement.getAttribute("data-theme")) || preferredTheme();
}

function storeTheme(theme) {
  try {
    localStorage.setItem("slap-theme", theme);
  } catch (e) {}
}

function applyTheme(theme) {
  theme = normalizeTheme(theme) || preferredTheme();
  document.documentElement.setAttribute("data-theme", theme);
}

function setTheme(theme) {
  theme = normalizeTheme(theme) || preferredTheme();
  applyTheme(theme);
  storeTheme(theme);
}

document.addEventListener("click", function (e) {
  var btn = e.target.closest("[data-action]");
  if (!btn) return;

  var action = btn.getAttribute("data-action");

  if (action === "toggle-theme") {
    setTheme(currentTheme() === "dark" ? "light" : "dark");
  }

  if (action === "delete-lesson") {
    if (!confirm("Delete this lesson?")) return;
    fetch(btn.getAttribute("data-url"), { method: "DELETE" }).then(function (r) {
      if (r.ok) window.location.href = btn.getAttribute("data-redirect");
      else r.text().then(function (text) { showRequestError(requestErrorMessage(r.status, text)); });
    }, function () {
      showRequestError(requestErrorMessage(0, ""));
    });
  }

  if (action === "history-back") {
    history.back();
  }

  if (action === "dismiss-request-error") {
    hideRequestError();
  }

  if (action === "revoke-all") {
    if (!confirm("Revoke all queued registrations?")) return;
    document.getElementById(btn.getAttribute("data-form")).submit();
  }

  if (action === "copy") {
    // the button sits inside a <summary>; don't toggle the row
    e.preventDefault();
    navigator.clipboard.writeText(btn.getAttribute("data-copy")).then(function () {
      var label = btn.textContent;
      btn.textContent = "[copied]";
      setTimeout(function () { btn.textContent = label; }, 1000);
    });
  }

  if (action === "open-all") {
    var d = document.querySelectorAll(btn.getAttribute("data-target"));
    var s = ![].slice.call(d).every(function (x) { return x.open; });
    d.forEach(function (x) { x.open = s; });
  }
});

// Failed requests: htmx swaps nothing on an error response, so without this a
// failed [register] or [submit review] would look like a click that did
// nothing. The server answers htmx requests with a plain-text message; show
// it in the #request-error toast until dismissed or the next request succeeds.
function requestErrorMessage(status, text) {
  if (status === 0) return "Network error: the server is unreachable. Try again.";
  if (status === 401) return "Your session has expired. Sign in again in another tab, then retry: what you typed is kept here.";
  text = (text || "").trim();
  if (text && text.charAt(0) !== "<" && text.length <= 300) return text;
  return "Request failed (HTTP " + status + "). Try again.";
}

function showRequestError(message) {
  var box = document.getElementById("request-error");
  if (!box) {
    alert(message);
    return;
  }
  document.getElementById("request-error-text").textContent = message;
  box.classList.remove("hidden");
}

function hideRequestError() {
  var box = document.getElementById("request-error");
  if (box) box.classList.add("hidden");
}

document.addEventListener("htmx:responseError", function (e) {
  var xhr = e.detail.xhr;
  showRequestError(requestErrorMessage(xhr.status, xhr.responseText));
});

document.addEventListener("htmx:sendError", function () {
  showRequestError(requestErrorMessage(0, ""));
});

document.addEventListener("htmx:afterRequest", function (e) {
  if (e.detail.successful) hideRequestError();
});

// Recently used lesson descriptions with their start time ({description,
// time}), newest first, kept in localStorage so the "add lesson" form can
// offer them as presets.
var RECENT_LESSON_DESCRIPTIONS_KEY = "slap-lesson-descriptions";
var RECENT_LESSON_DESCRIPTIONS_MAX = 5;

function loadRecentLessonDescriptions() {
  try {
    var list = JSON.parse(localStorage.getItem(RECENT_LESSON_DESCRIPTIONS_KEY));
    if (Array.isArray(list)) {
      return list.map(function (e) {
        // earlier versions stored bare description strings
        return typeof e === "string" ? { description: e, time: "" } : e;
      }).filter(function (e) {
        return e && typeof e.description === "string" && e.description.trim();
      });
    }
    // migrate the single description remembered by earlier versions
    var last = localStorage.getItem("slap-lesson-description");
    return last && last.trim() ? [{ description: last, time: "" }] : [];
  } catch (e) {
    return [];
  }
}

function saveRecentLessonDescription(description, time) {
  if (!description.trim()) return;
  time = time || "";
  // the same description at another time (e.g. a second group) is a
  // separate preset
  var list = loadRecentLessonDescriptions().filter(function (e) {
    return e.description !== description || (e.time || "") !== time;
  });
  list.unshift({ description: description, time: time });
  try {
    localStorage.setItem(RECENT_LESSON_DESCRIPTIONS_KEY,
      JSON.stringify(list.slice(0, RECENT_LESSON_DESCRIPTIONS_MAX)));
    localStorage.removeItem("slap-lesson-description");
  } catch (e) {}
}

function lessonPresetLabel(description) {
  var line = description.trim().split("\n")[0].replace(/^#+\s*/, "").trim();
  return line.length > 40 ? line.slice(0, 39) + "…" : line;
}

function renderLessonPresets(textarea, timeInput, recent, configDefault) {
  var container = document.getElementById("lesson-presets");
  if (!container || !recent.length) return;
  function addPreset(label, description, time) {
    var button = document.createElement("button");
    button.type = "button";
    button.className = "text-blue-400 hover:text-blue-300 text-xs";
    button.textContent = "[" + label + "]";
    button.title = description;
    button.addEventListener("click", function () {
      textarea.value = description;
      if (time && timeInput) timeInput.value = time;
      textarea.focus();
    });
    container.appendChild(button);
  }
  recent.forEach(function (e) {
    var label = lessonPresetLabel(e.description);
    addPreset(e.time ? label + " " + e.time : label, e.description, e.time);
  });
  var isRecent = recent.some(function (e) { return e.description === configDefault; });
  if (configDefault.trim() && !isRecent) {
    addPreset("default", configDefault);
  }
  container.classList.remove("hidden");
}

// Initialize all accordions when the DOM is loaded
document.addEventListener("DOMContentLoaded", function () {
  applyTheme(currentTheme());

  const accordionHeaders = document.querySelectorAll(".accordion-header");

  accordionHeaders.forEach((header) => {
    const content = header.nextElementSibling;
    if (content && content.classList.contains("accordion-content")) {
      header.addEventListener("click", function (event) {
        event.preventDefault();
        toggleAccordion(this);
      });
    }
  });

  // Track which review was just submitted so we close it after refresh.
  var submittedRecordId = null;

  document.addEventListener("htmx:afterRequest", function (event) {
    if (!event.detail.successful) return;

    var elt = event.detail.elt || event.target;
    if (elt && elt.classList && elt.classList.contains("lesson-review-form")) {
      var details = elt.closest("details");
      if (details) submittedRecordId = details.getAttribute("data-record-id");
      elt.reset();
      return;
    }

    if (event.target.closest && event.target.closest("form")) {
      document.body.dispatchEvent(new CustomEvent("refreshLessons"));
    }
  });

  // Save open state and textarea content before htmx swaps lesson records.
  var openRecords = {};
  var savedTextareas = {};
  document.addEventListener("htmx:beforeSwap", function (event) {
    if (event.detail.target.id !== "lesson-task-records") return;
    openRecords = {};
    savedTextareas = {};
    event.detail.target.querySelectorAll("details[data-record-id]").forEach(function (d) {
      var id = d.getAttribute("data-record-id");
      if (d.open) openRecords[id] = true;
      var ta = d.querySelector("textarea");
      if (ta && ta.value) savedTextareas[id] = ta.value;
    });
    // The just-submitted record should be closed after refresh; don't restore its textarea.
    if (submittedRecordId) {
      delete openRecords[submittedRecordId];
      delete savedTextareas[submittedRecordId];
      submittedRecordId = null;
    }
  });

  // Restore open state and textarea content after htmx swaps lesson records.
  document.addEventListener("htmx:afterSwap", function (event) {
    if (event.detail.target.id !== "lesson-task-records") return;
    event.detail.target.querySelectorAll("details[data-record-id]").forEach(function (d) {
      var id = d.getAttribute("data-record-id");
      if (openRecords[id]) d.open = true;
      var ta = d.querySelector("textarea");
      if (ta && savedTextareas[id]) ta.value = savedTextareas[id];
    });
    openRecords = {};
    savedTextareas = {};
  });

  // Remember the last few descriptions (and start times) used to create a
  // lesson: prefill the "add lesson" form with the latest one (overriding the
  // configured default) and offer all of them as presets.
  var lessonDescription = document.getElementById("lesson-description");
  var lessonTime = document.getElementById("lesson-time");
  if (lessonDescription) {
    var configDefault = lessonDescription.defaultValue;
    var recent = loadRecentLessonDescriptions();
    if (recent.length) {
      lessonDescription.value = recent[0].description;
      if (recent[0].time && lessonTime) lessonTime.value = recent[0].time;
    }
    renderLessonPresets(lessonDescription, lessonTime, recent, configDefault);
    if (lessonDescription.form) {
      lessonDescription.form.addEventListener("submit", function () {
        saveRecentLessonDescription(lessonDescription.value, lessonTime && lessonTime.value);
      });
    }
  }
});

// Prompter: teacher notes are never shown inline, so a teacher can screen-share
// slap. A second, unshared window, the prompter (/prompter), shows the notes of
// whichever student the other windows have in focus; they talk over a
// BroadcastChannel. While no prompter answers, .prompter-hint buttons point at
// it wherever notes exist.
var prompterChannel = window.BroadcastChannel ? new BroadcastChannel("slap-prompter") : null;
var prompterOpen = false;
var prompterFocus = null;

function prompterSend(msg) {
  if (prompterChannel) prompterChannel.postMessage(msg);
}

function prompterSetFocus(studentID, taskID) {
  if (!studentID) return;
  prompterFocus = { student: studentID, task: taskID || "" };
  prompterSend({ type: "focus", student: studentID, task: taskID || "" });
}

function prompterUpdateHints() {
  document.querySelectorAll(".prompter-hint").forEach(function (el) {
    el.classList.toggle("hidden", prompterOpen);
  });
}

document.addEventListener("click", function (e) {
  var btn = e.target.closest("[data-action]");
  if (btn && btn.getAttribute("data-action") === "open-prompter") {
    window.open("/prompter", "slap-prompter", "popup,width=640,height=800");
  }
  // [copy]: puts the text of the element named by data-copy on the clipboard.
  if (btn && btn.getAttribute("data-action") === "copy" && navigator.clipboard) {
    var src = document.getElementById(btn.getAttribute("data-copy"));
    if (src) navigator.clipboard.writeText(src.textContent.trim());
  }
  // [insert into review] (prompter): sends the text of data-copy to the
  // shared window, which appends it to the open review of that student and
  // task and confirms; without a confirmation the button says so.
  if (btn && btn.getAttribute("data-action") === "insert-review" && prompterChannel) {
    var text = document.getElementById(btn.getAttribute("data-copy"));
    if (!text) return;
    pendingReview = btn;
    btn.textContent = "[sending…]";
    prompterSend({
      type: "insert-review",
      student: btn.getAttribute("data-student"),
      task: btn.getAttribute("data-task"),
      text: text.textContent.trim()
    });
    setTimeout(function () {
      if (pendingReview === btn) {
        pendingReview = null;
        btn.textContent = "[no open review for this student]";
      }
    }, 800);
  }
});

// The prompter's [insert into review] button waiting for a confirmation.
var pendingReview = null;

// prompterReviewField finds, in a shared window, the review textarea of the
// student's task: their record on the lesson page (opened if folded) or the
// feedback form on the task page.
function prompterReviewField(student, task) {
  var records = document.querySelectorAll("details[data-prompter-student][data-prompter-task]");
  for (var i = 0; i < records.length; i++) {
    var d = records[i];
    if (d.getAttribute("data-prompter-student") === student && d.getAttribute("data-prompter-task") === task) {
      var field = d.querySelector('textarea[name="content"]');
      if (field) {
        d.open = true;
        return field;
      }
    }
  }
  var focus = document.querySelector("[data-prompter-focus]");
  if (focus && focus.getAttribute("data-prompter-focus") === student && focus.getAttribute("data-prompter-task") === task) {
    return document.getElementById("journal-content");
  }
  return null;
}

document.addEventListener("DOMContentLoaded", function () {
  if (!prompterChannel) return;

  if (document.getElementById("prompter")) {
    // This is the prompter. Refocusing the shown student (lesson records
    // refresh, a new shared tab) must not wipe a note being typed.
    var shown = null;
    prompterChannel.onmessage = function (e) {
      if (e.data.type === "ping") prompterSend({ type: "pong" });
      if (e.data.type === "review-inserted" && pendingReview) {
        pendingReview.textContent = "[inserted ✓]";
        pendingReview = null;
      }
      var key = e.data.student + "|" + (e.data.task || "");
      if (e.data.type === "focus" && key !== shown) {
        shown = key;
        var url = "/prompter/user/" + encodeURIComponent(e.data.student);
        if (e.data.task) url += "?task=" + encodeURIComponent(e.data.task);
        htmx.ajax("GET", url, "#prompter");
      }
    };
    // Opening the own-question row puts the cursor in its text box.
    document.addEventListener("toggle", function (e) {
      var d = e.target;
      if (d.open && d.classList && d.classList.contains("prompter-ask")) {
        var field = d.querySelector("textarea");
        if (field) field.focus();
      }
    }, true);
    window.addEventListener("pagehide", function () { prompterSend({ type: "bye" }); });
    prompterSend({ type: "hello" });
    return;
  }

  prompterChannel.onmessage = function (e) {
    if (e.data.type === "pong" || e.data.type === "hello") prompterOpen = true;
    if (e.data.type === "bye") prompterOpen = false;
    if (e.data.type === "hello" && prompterFocus) prompterSetFocus(prompterFocus.student, prompterFocus.task);
    if (e.data.type === "insert-review") {
      var field = prompterReviewField(e.data.student, e.data.task);
      if (field) {
        field.value = field.value.trim() ? field.value.replace(/\s+$/, "") + "\n\n" + e.data.text : e.data.text;
        field.dispatchEvent(new Event("input", { bubbles: true }));
        field.focus();
        prompterSend({ type: "review-inserted" });
      }
    }
    prompterUpdateHints();
  };
  prompterSend({ type: "ping" });
  // Without an answer the prompter is closed: reveal the hints.
  setTimeout(prompterUpdateHints, 300);

  var focus = document.querySelector("[data-prompter-focus]");
  if (focus) prompterSetFocus(focus.getAttribute("data-prompter-focus"), focus.getAttribute("data-prompter-task"));

  // Lesson page: the opened record's student is in focus.
  document.addEventListener("toggle", function (e) {
    var d = e.target;
    if (d.open && d.getAttribute && d.getAttribute("data-prompter-student")) {
      prompterSetFocus(d.getAttribute("data-prompter-student"), d.getAttribute("data-prompter-task"));
    }
  }, true);

  // Students table: a click on a row (outside its links) focuses that
  // student; the notes label also opens the prompter.
  document.addEventListener("click", function (e) {
    var row = e.target.closest("tr[data-prompter-student]");
    if (!row) return;
    var link = e.target.closest("a");
    if (link && row.contains(link)) return;
    prompterSetFocus(row.getAttribute("data-prompter-student"));
  });

  // Swapped-in lesson records carry fresh hints.
  document.addEventListener("htmx:afterSwap", prompterUpdateHints);
});
