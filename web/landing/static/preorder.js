// Summary of the preorder (ECR-04, story 1.2). When the embedded checkout
// of Polar has loaded, "Pay" asks the Service for the payment session in
// JSON and opens it over the summary; closing it leaves the summary, and a
// refused card shows the message of the merchant inside it. Without this
// script, without the script of Polar, or when anything fails, the form is
// sent as usual and the Service redirects to the payment page. No card
// number nor any means of payment passes through this page.
(function () {
  "use strict";

  var form = document.querySelector("form[data-preorder-checkout]");
  if (!form || !window.fetch || !window.URLSearchParams || !window.FormData) {
    return;
  }
  var busy = false;

  form.addEventListener("submit", function (event) {
    var embed = window.Polar && window.Polar.EmbedCheckout;
    if (!embed || typeof embed.create !== "function") {
      return;
    }
    event.preventDefault();
    if (busy) {
      return;
    }
    busy = true;
    var link = "";

    fetch(form.action, {
      method: "POST",
      credentials: "same-origin",
      headers: { Accept: "application/json" },
      body: new URLSearchParams(new FormData(form)),
    })
      .then(function (response) {
        if (!response.ok) {
          throw new Error("checkout answered " + response.status);
        }
        return response.json();
      })
      .then(function (data) {
        if (!data || typeof data.checkout_url !== "string" || data.checkout_url.indexOf("https://") !== 0) {
          throw new Error("no https payment link");
        }
        link = data.checkout_url;
        return embed.create(link, { theme: "dark" });
      })
      .then(function (checkout) {
        busy = false;
        checkout.addEventListener("success", function (e) {
          var target = e && e.detail && e.detail.successURL;
          if (typeof target === "string" && target !== "") {
            e.preventDefault();
            window.location.assign(target);
          }
        });
      })
      .catch(function () {
        busy = false;
        if (link !== "") {
          // The session exists: open its page rather than ask for another.
          window.location.assign(link);
          return;
        }
        // The normal submission shows the reason (limit, provider) or
        // redirects to the payment page.
        form.submit();
      });
  });
})();
