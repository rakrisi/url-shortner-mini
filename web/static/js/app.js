function dashboard() {
  return {
    links: [],
    query: "",
    form: { url: "", alias: "", title: "" },
    creating: false,
    error: "",
    created: null,
    toast: "",
    toastTimer: null,

    async load() {
      try {
        const response = await fetch("/api/links", {
          headers: { Accept: "application/json" },
        });
        if (response.status === 401) return this.toLogin();
        if (!response.ok) throw new Error("Could not load links.");
        const data = await response.json();
        this.links = data.links || [];
      } catch (error) {
        this.error = error.message || "Could not load links.";
      }
    },

    get totalClicks() {
      return this.links.reduce((total, link) => total + link.click_count, 0);
    },

    get topLink() {
      const top = this.links.reduce(
        (best, link) => (link.click_count > (best?.click_count ?? 0) ? link : best),
        null
      );
      return top ? "/" + top.code : "—";
    },

    get topLinkClicks() {
      return this.links.reduce((max, link) => Math.max(max, link.click_count), 0);
    },

    get filtered() {
      const needle = this.query.trim().toLowerCase();
      if (!needle) return this.links;
      return this.links.filter((link) =>
        `${link.code} ${link.title} ${link.target_url}`.toLowerCase().includes(needle)
      );
    },

    async create() {
      this.error = "";
      this.created = null;
      this.creating = true;
      try {
        const response = await fetch("/api/links", {
          method: "POST",
          headers: { "Content-Type": "application/json", Accept: "application/json" },
          body: JSON.stringify(this.form),
        });
        const data = await response.json().catch(() => ({}));
        if (response.status === 401) return this.toLogin();
        if (!response.ok) {
          this.error = data.error || "Could not create the link.";
          return;
        }
        this.links.unshift(data);
        this.created = data;
        this.form = { url: "", alias: "", title: "" };
      } catch (error) {
        this.error = "Network error — is the server running?";
      } finally {
        this.creating = false;
      }
    },

    async remove(link) {
      if (!confirm(`Delete /${link.code}? This cannot be undone.`)) return;
      try {
        const response = await fetch(`/api/links/${encodeURIComponent(link.code)}`, {
          method: "DELETE",
        });
        if (response.status === 401) return this.toLogin();
        if (!response.ok) throw new Error("Could not delete the link.");
        this.links = this.links.filter((item) => item.code !== link.code);
        if (this.created && this.created.code === link.code) this.created = null;
        this.showToast("Link deleted");
      } catch (error) {
        this.showToast(error.message || "Could not delete the link.");
      }
    },

    async copy(value) {
      if (!value) return;
      try {
        await navigator.clipboard.writeText(value);
        this.showToast("Copied to clipboard");
      } catch (error) {
        this.showToast("Copy failed — copy it manually");
      }
    },

    async logout() {
      try {
        await fetch("/api/logout", { method: "POST" });
      } catch (error) {
        // Navigate to the login page even if the request fails.
      }
      window.location.href = "/login";
    },

    toLogin() {
      window.location.href = "/login";
    },

    showToast(message) {
      this.toast = message;
      clearTimeout(this.toastTimer);
      this.toastTimer = setTimeout(() => (this.toast = ""), 2200);
    },

    formatDate(value) {
      return new Date(value).toLocaleDateString(undefined, {
        day: "numeric",
        month: "short",
        year: "numeric",
      });
    },
  };
}

function login() {
  return {
    password: "",
    busy: false,
    error: "",

    async submit() {
      this.busy = true;
      this.error = "";
      try {
        const response = await fetch("/api/login", {
          method: "POST",
          headers: { "Content-Type": "application/json", Accept: "application/json" },
          body: JSON.stringify({ password: this.password }),
        });
        if (response.status === 204) {
          window.location.href = "/";
          return;
        }
        const data = await response.json().catch(() => ({}));
        this.error = data.error || "Login failed.";
      } catch (error) {
        this.error = "Network error — is the server running?";
      } finally {
        this.busy = false;
      }
    },
  };
}
