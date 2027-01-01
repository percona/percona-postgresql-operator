document.addEventListener('DOMContentLoaded', function () {  

 // Auto-detect which operator product this is from the URL path  
 var path = window.location.pathname;  
 var product = path.startsWith('/percona-operator-for-postgresql/') ? 'operator-postgresql'  
 : path.startsWith('/percona-operator-for-mongodb/') ? 'operator-mongodb'  
 : path.startsWith('/percona-operator-for-xtradb-cluster/') ? 'operator-xtradb'  
 : path.startsWith('/percona-operator-for-mysql/') ? 'operator-mysql'  
 : null;

 // Only track if we're on a known operator doc site  
 if (!product) return;

 var debounceTimer;  
 document.addEventListener('input', function (event) {
 if (!event.target.matches('.topbar-search .ais-SearchBox-input') || typeof posthog === 'undefined') return;
 var query = event.target.value.trim();
 if (query.length < 3) return; // skip very short strings

 clearTimeout(debounceTimer);  
 debounceTimer = setTimeout(function () {  
 posthog.capture('docs_search', {  
 query: query,  
 product: product,  
 $pathname: window.location.pathname,  
 $current_url: window.location.href  
 });  
 }, 600); // fire after user pauses typing for 600ms  
 });  
});  