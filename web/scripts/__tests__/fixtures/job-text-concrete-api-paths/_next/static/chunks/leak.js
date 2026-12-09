// Concrete ids are real job links, not route templates: must still be flagged.
o.f.request("/v1/jobs/123/reports", "post");
o.f.request("/v1/jobs/123/apply-kit", "get");
o.f.request("/v1/jobs/{id}/reports/extra", "get");
var link = "/en/jobs/123";
