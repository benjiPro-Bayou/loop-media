// Kept out of index.html so the page runs under script-src 'self'.
window.ui = SwaggerUIBundle({
  url: "../openapi/v1.json",
  dom_id: "#swagger-ui",
  deepLinking: true,
  persistAuthorization: false,
  tryItOutEnabled: false,
});
