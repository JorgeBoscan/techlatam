// CloudFront Function (viewer request, cloudfront-js-2.0). The site is stored
// in S3 under short keys (en/faq, not en/faq/ or en/faq/index.html), so a URL
// with one trailing slash names no object. Drop that one slash; "/" stays,
// since default_root_object serves it. The query string arrives separately in
// event.request.querystring and is never touched.
function handler(event) {
  var request = event.request;
  if (request.uri.length > 1 && request.uri.charAt(request.uri.length - 1) === "/") {
    request.uri = request.uri.slice(0, -1);
  }
  return request;
}
