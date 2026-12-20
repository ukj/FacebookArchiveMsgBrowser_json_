"use strict";

(() => {
	const pollIntervalMs = 2000;
	const form = document.getElementById("search-form");
	const typeSelect = document.getElementById("type-select");
	const chatSelect = document.getElementById("chat-select");
	const monthForm = document.getElementById("month-form");
	const monthSelect = document.getElementById("month-select");

	if (form && typeSelect && chatSelect) {
		typeSelect.addEventListener("change", () => {
			chatSelect.value = "";
			form.submit();
		});
		chatSelect.addEventListener("change", () => {
			form.submit();
		});
	}

	if (monthForm && monthSelect) {
		monthSelect.addEventListener("change", () => {
			monthForm.submit();
		});
	}

	function sendPoll() {
		fetch("/poll", { method: "POST", keepalive: true }).catch(() => {});
	}

	sendPoll();
	setInterval(sendPoll, pollIntervalMs);
	document.addEventListener("visibilitychange", () => {
		if (!document.hidden) {
			sendPoll();
		}
	});
})();
