package deploy_test

import "testing"

// The sign-in return page is exported as auth/callback.html. CloudFront has no
// rewrite for it, so the address /auth/callback only works if upload-site.sh
// also uploads the page under the key auth/callback, as an HTML page that is
// never cached, and invalidates it. (The shared invalidation list in
// upload_site_test.go is not touched here.)
func TestUploadServesTheSignInCallbackAddress(t *testing.T) {
	t.Parallel()
	e := newAwsEnv(t)
	files := sampleBuild("v1")
	files["auth/callback.html"] = "callback v1"
	files["auth/callback.txt"] = "callback payload"
	e.writeBuild(files)
	mustPass(t, e.uploadDefault())

	got := e.bucket()
	copyObj, ok := got["auth/callback"]
	if !ok {
		t.Fatal("the bucket has no object under the key auth/callback, so /auth/callback would not be served")
	}
	if copyObj.ContentType != htmlType || copyObj.CacheControl != cacheNone {
		t.Errorf(
			"auth/callback has %q and %q, want %q and %q",
			copyObj.ContentType,
			copyObj.CacheControl,
			htmlType,
			cacheNone,
		)
	}

	var invalidated []string
	for _, ev := range e.events() {
		if ev.Kind == "invalidate" {
			invalidated = append(invalidated, ev.Paths...)
		}
	}
	if !contains(invalidated, "/auth*") {
		t.Errorf("the invalidation paths %q do not cover /auth*, so an old callback page could be served", invalidated)
	}
}
