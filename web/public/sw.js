self.addEventListener('push',e=>e.waitUntil(self.registration.showNotification("Askbox",{body:"質問に新しいお知らせがあります。",tag:"askbox"})))
self.addEventListener('notificationclick',e=>{e.notification.close();e.waitUntil(self.clients.openWindow('/#mine'))})
