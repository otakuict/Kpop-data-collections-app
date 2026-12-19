const {test,expect}=require('@playwright/test');

test('neon badges retain their colors and card link matches the detail link',async({page})=>{
 const example='https://ganknow.com/services/example-post';
 await page.addInitScript(()=>{
  localStorage.setItem('bias.wishlist-welcome.hidden.v1','1');
  localStorage.setItem('bias.analytics-consent.v1',JSON.stringify({choice:'rejected',expiresAt:Date.now()+86400000}));
 });
 await page.route('**/api/facets',route=>route.fulfill({json:{groups:[],total:1,ready:1}}));
 await page.route('**/api/sets?**',route=>route.fulfill({json:{items:[{id:1,title:'Test set',group:'LE SSERAFIM',source:'yoichi69',date:'2026-12-15',images:[],example,notes:'',style:{}}],total:1}}));
 await page.goto('/');
 const card=page.locator('.gallery-card');
 await expect(card).toBeVisible();
 await expect(card.locator('.source-badge')).toHaveCSS('color','rgb(212, 191, 38)');
 expect(await card.locator('.group-tag').evaluate(node=>getComputedStyle(node).boxShadow)).not.toBe('none');
 await expect(card.getByRole('link',{name:'Open example post for Test set'})).toHaveAttribute('href',example);
 await card.getByRole('button',{name:'Test set',exact:true}).click();
 await expect(page.getByRole('dialog').getByRole('link',{name:'Open example post'})).toHaveAttribute('href',example);
});
