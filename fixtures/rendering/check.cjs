const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const crypto = require('node:crypto');
const {execFileSync} = require('node:child_process');
const {chromium} = require('playwright');

const root = path.resolve(__dirname, '../..');
const binary = path.resolve(process.argv[2]);
const output = path.resolve(process.argv[3]);
const themes = ['press', 'little-internet', 'minimal', 'press-gazette', 'press-broadsheet', 'docs', ...fs.readdirSync(path.join(root, 'contrib/themes'), {withFileTypes:true})
  .filter(entry => entry.isDirectory()).map(entry => entry.name).sort()];
const layouts = {
  home: '', collections: 'groups/', collection: 'groups/building-the-blog/', post: 'posts/hello-world/', standing: 'pages/about/',
  manual: 'docs/v/0.0.36/', tag: 'tags/meta/', author: 'authors/me/', showcase: 'showcase/', deck: 'showcase/slides/'
};

function build(theme, dir) {
  const fixture = path.join(root, 'fixtures/local');
  for (const name of ['content','authors','personas']) {
    fs.cpSync(path.join(fixture,name),path.join(dir,name),{recursive:true});
  }
  fs.cpSync(path.join(__dirname,'content'),path.join(dir,'content'),{recursive:true});
  for (const name of ['now','uses']) {
    fs.copyFileSync(path.join(root,'fixtures/mixed/content/pages',name+'.md'),path.join(dir,'content/pages',name+'.md'));
  }
  fs.cpSync(path.join(root,'internal/showcase/assets'),path.join(dir,'content/assets'),{recursive:true});
  fs.copyFileSync(path.join(root,'internal/showcase/showcase.md'),path.join(dir,'content/showcase.md'));
  fs.cpSync(path.join(root,'site/themes/docs'),path.join(dir,'themes/docs'),{recursive:true});
  fs.cpSync(path.join(root,'contrib/themes'),path.join(dir,'themes'),{recursive:true});
  fs.cpSync(path.join(root,'examples/colophon-manual/manual'),path.join(dir,'manual'),{recursive:true});
  fs.appendFileSync(path.join(dir,'manual/index.md'),'\n[[group:navbar|Browse group]]\n');
  const config = fs.readFileSync(path.join(fixture,'colophon.yaml'),'utf8')
    .replace('theme: default', 'theme: '+theme+'\n    groups:\n      building-the-blog: {title: Building the blog}\n      navbar: {listed: false}\n    documentation:\n      directory: manual\n      versions: ["0.0.34", "0.0.35", "0.0.36"]');
  fs.writeFileSync(path.join(dir,'colophon.yaml'),config);
  execFileSync(binary,['build'],{cwd:dir,env:{...process.env,SITE_URL:'https://fixture.test'}});
}

function checkCollections(dir) {
  const base = 'https://fixture.test/blog';
  for (const name of fs.readdirSync(path.join(__dirname,'content/posts'))) fs.unlinkSync(path.join(dir,'content/posts',name));
  const post = path.join(dir,'content/posts/hello-world.md');
  fs.appendFileSync(post,'\n[[group:navbar|Browse the navbar]]\n');
  const uses = path.join(dir,'content/pages/uses.md');
  fs.writeFileSync(uses,fs.readFileSync(uses,'utf8').replace('type: page','type: page\ngroup: pages'));
  const configPath=path.join(dir,'colophon.yaml');
  fs.writeFileSync(configPath,fs.readFileSync(configPath,'utf8').replace('    groups:', '    groups:\n      nav_pages: {listed: true, title: Site pages}'));
  execFileSync(binary,['build'],{cwd:dir,env:{...process.env,SITE_URL:base}});
  const directory=fs.readFileSync(path.join(dir,'public/groups/index.html'),'utf8');
  assert.ok(directory.includes('href="/blog/groups/nav-pages/">Site pages</a>'));
  assert.ok(!directory.includes('href="/blog/groups/navbar/"'));
  const theme = path.join(dir,'themes','press');
  fs.mkdirSync(theme,{recursive:true});
  for (const file of ['index.html','page.html']) {
    fs.copyFileSync(path.join(__dirname,'collections.html'),path.join(theme,file));
  }
  execFileSync(binary,['build'],{cwd:dir,env:{...process.env,SITE_URL:base}});
  const files = ['rss.xml','atom.xml','feed.json'];
  const readFeed = file => fs.readFileSync(path.join(dir,'public/groups/navbar',file),'utf8');
  const first = files.map(readFeed);
  const json = JSON.parse(first[2]);
  assert.equal(json.feed_url,base+'/groups/navbar/feed.json');
  assert.equal(json.home_page_url,base+'/groups/navbar/');
  assert.deepEqual(json.items.map(item=>item.id),[base+'/posts/hello-world/',base+'/pages/about/']);
  assert.ok(json.items[0].content_html.includes('href="/blog/groups/navbar/"'));
  for (const [i,file] of files.entries()) assert.ok(first[i].includes(base+'/groups/navbar/'+file));
  execFileSync(binary,['build'],{cwd:dir,env:{...process.env,SITE_URL:base}});
  assert.deepEqual(files.map(readFeed),first);
  for (const slug of ['', 'tags/meta/', 'authors/me/', 'posts/hello-world/', 'pages/about/']) {
    const text = fs.readFileSync(path.join(dir,'public',slug,'index.html'),'utf8').trim();
    const listing = slug === '' || slug.startsWith('tags/') || slug.startsWith('authors/');
    const index = slug === 'tags/meta/' ? 'Hello World;' : 'Hello World;Markdown &amp; Style Showcase;';
    assert.equal(text,'About;Hello World;|About;Hello World;|About;|About;|Now;About;Uses;Documentation;|Now;About;Uses;Documentation;|Uses;|'+(listing ? index : '')+'|groups/navbar/|/blog/groups/navbar/|https://fixture.test/blog/groups/navbar/|/blog/pages/about/;/blog/posts/hello-world/;',slug);
  }
}

async function run() {
  const temp = fs.mkdtempSync(path.join(os.tmpdir(),'colophon-render-'));
  fs.mkdirSync(output,{recursive:true});
  const browser = await chromium.launch({executablePath:process.env.CHROMIUM_PATH});
  const hashes = {};
  try {
    for (const theme of themes) {
      const dir = path.join(temp,theme);
      build(theme,dir);
      for (const name of ['style.css','base.css']) {
        const stylesheet = path.join(dir,'public',name);
        if (fs.existsSync(stylesheet)) hashes[theme+'-'+name] = crypto.createHash('sha256').update(fs.readFileSync(stylesheet)).digest('hex');
      }
      const page = await browser.newPage({viewport:{width:1200,height:850}, reducedMotion:'reduce'});
      await page.route('**/*',async route => {
        const url = new URL(route.request().url());
        if (url.origin !== 'https://fixture.test') return route.abort();
        let file = path.join(dir,'public',decodeURIComponent(url.pathname));
        if (url.pathname.endsWith('/')) file = path.join(file,'index.html');
        return fs.existsSync(file) ? route.fulfill({path:file}) : route.fulfill({status:404,body:''});
      });
      for (const [layout,slug] of Object.entries(layouts)) {
        const key = theme+'-'+layout;
        const response = await page.goto('https://fixture.test/'+slug);
        assert.equal(response.status(),200,key);
        const html = await response.text();
        hashes[key] = crypto.createHash('sha256').update(html).digest('hex');
        if (theme === 'docs') {
          if (layout === 'showcase') {
            const viewport = page.viewportSize();
            for (const width of [1640, 1920]) {
              await page.setViewportSize({...viewport, width});
              const dimensions = await page.evaluate(() => {
                const header = document.querySelector('.binding');
                const chapter = document.querySelector('.chapters > nav > a');
                const label = chapter.getBoundingClientRect().left + parseFloat(getComputedStyle(chapter).paddingLeft);
                const edge = header.getBoundingClientRect().right - parseFloat(getComputedStyle(header).paddingRight);
                return {
                  leftGap: label - header.querySelector('.brand').getBoundingClientRect().left,
                  overflow: document.documentElement.scrollWidth - window.innerWidth,
                  gap: edge - document.querySelector('.rail').getBoundingClientRect().right,
                  article: document.querySelector('.post-main').getBoundingClientRect().width
                };
              });
              assert.ok(dimensions.overflow <= 0, key+' page fits at '+width);
              assert.ok(Math.abs(dimensions.leftGap) < 1, key+' chapters align with logo at '+width);
              assert.ok(Math.abs(dimensions.gap) < 1, key+' outline aligns with header at '+width);
              assert.ok(dimensions.article >= 850, key+' article uses wide screen at '+width);
            }
            await page.setViewportSize(viewport);
            const checkOutline = async index => {
              await page.waitForFunction(i => {
                const rail = document.querySelector('.rail');
                const link = [...rail.querySelectorAll('.toc a')].at(i);
                const active = rail.querySelectorAll('[aria-current="location"]');
                if (active.length !== 1 || active[0] !== link) return false;
                const item = link.getBoundingClientRect();
                const bounds = rail.getBoundingClientRect();
                return item.height > 0 && item.top >= bounds.top - 1 && item.bottom <= bounds.bottom + 1;
              }, index, {timeout:5000});
            };
            await checkOutline(0);
            await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight));
            await checkOutline(-1);
            await page.evaluate(() => window.scrollTo(0, 0));
            await checkOutline(0);
            assert.equal(await page.locator('.rail').evaluate(rail => rail.scrollTop), 0, key);
          }
          // The fixture has three example editions but no published site history.
          assert.equal(await page.locator('.binding .versions').count(), 0, key);
        }
        if (layout === 'collection' || layout === 'collections') {
          const expected = layout === 'collection' ? ['/posts/a-colophon-blog-on-cloudflare-pages-and-r2/', '/posts/i-wrote-my-own-site-generator-should-you-use-it/', '/posts/wiring-the-blog-into-the-indieweb/'] : ['/groups/building-the-blog/','/groups/topbar/'];
          assert.ok(await page.locator('.group-list li').evaluateAll(rows => rows.every(row => getComputedStyle(row).borderBottomWidth === '0px')),key);
          if (layout === 'collections') assert.equal(await page.locator('.group-list li').first().innerText().then(text => text.replace(/\s+/g,' ').trim()), 'Building the blog 3 entries');
          assert.deepEqual(await page.locator('.group-list a').evaluateAll(links => links.map(a=>a.getAttribute('href'))),expected,key);
        }
        if (layout === 'collection') {
          for (const file of ['rss.xml','atom.xml','feed.json']) {
            assert.ok(await page.locator('link[rel="alternate"][href="https://fixture.test/groups/building-the-blog/'+file+'"]').count());
            assert.ok(await page.locator('a[href="/groups/building-the-blog/'+file+'"]').count());
          }
        }
        if (layout === 'home') {
          assert.ok(await page.locator('header a[href="/groups/"], nav a[href="/groups/"]').count(),key);
        }
        if (layout === 'tag') {
          for (const file of ['rss.xml','atom.xml','feed.json']) {
            const route='/tags/meta/'+file;
            assert.ok(await page.locator('link[rel="alternate"][href="https://fixture.test'+route+'"]').count(),key);
            for (const href of [route,'/'+file]) assert.ok(await page.locator('nav.tag-subscriptions a[href="'+href+'"]').isVisible(),key);
          }
          const tagFeed=JSON.parse(fs.readFileSync(path.join(dir,'public/tags/meta/feed.json')));
          assert.deepEqual(tagFeed.items.map(item=>item.title),['Hello World']);
          assert.equal(tagFeed.feed_url,'https://fixture.test/tags/meta/feed.json');
        }
        if (layout === 'manual') {
          if(theme === 'signal') {
            assert.ok(await page.locator('header.site .site-logo').isVisible(),key);
            assert.equal(await page.locator('.manual-outline a').first().evaluate(a=>getComputedStyle(a).display),'block');
          }
          const link = page.getByRole('link',{name:'Browse group'});
          assert.equal(await link.getAttribute('href'),'/groups/navbar/');
        }
        if (layout === 'standing') {
          assert.equal(await page.locator('nav.standing-links').count(),0);
        }
        if (layout === 'showcase' && ['press','little-internet','minimal','press-gazette','press-broadsheet'].includes(theme)) {
          const kettle = page.locator('picture[data-image-variants] img');
          await kettle.evaluate(img => img.decode());
          assert.match(await kettle.evaluate(img => img.currentSrc), /kettle-Light\.webp$/, key);
          if (theme === 'minimal') {
            await page.emulateMedia({colorScheme:'dark'});
          } else {
            await page.locator('input[name="appearance"][value="dark"]').evaluate(input => input.click());
          }
          await page.waitForFunction(() => document.querySelector('picture[data-image-variants] img').currentSrc.endsWith('kettle-Dark.webp'));
          await kettle.evaluate(img => img.decode());
          if (theme === 'minimal') {
            await page.emulateMedia({colorScheme:'light'});
          } else {
            await page.locator('input[name="appearance"][value="system"]').evaluate(input => input.click());
          }
          await page.waitForFunction(() => document.querySelector('picture[data-image-variants] img').currentSrc.endsWith('kettle-Light.webp'));
        }
        if (layout === 'showcase') {
          for (const selector of ['.e-content pre','.e-content table','.e-content img']) {
            assert.ok(await page.locator(selector).count(),key+' '+selector);
          }
        }
        await page.evaluate(() => document.fonts.ready);
        await page.screenshot({path:path.join(output,key+'.png'),animations:'disabled',fullPage:layout === 'tag'});
      }
      await page.close();
      if (theme === "press") checkCollections(dir);
    }
    const rows = Object.keys(layouts).map(layout => '<h2 id="'+layout+'">'+({collections:'Group directory',collection:'Building the blog'}[layout] || layout)+'</h2><div>'+themes.map(theme => {
      const file = theme+'-'+layout+'.png';
      return '<figure><figcaption>'+theme+'</figcaption><a href="'+file+'"><img alt="'+theme+' '+layout+'" src="'+file+'"></a></figure>';
    }).join('')+'</div>');
    fs.writeFileSync(path.join(output,'index.html'),'<!doctype html><html lang="en"><title>Theme comparisons</title><style>body{font:16px system-ui}div{display:flex;overflow:auto}figure{margin:4px}img{width:380px}</style><h1>Theme comparisons</h1>'+rows.join('')+'</html>');
    const golden = path.join(__dirname,'expected.json');
    if (process.argv.includes('--update')) fs.writeFileSync(golden,JSON.stringify(hashes,null,2)+'\n');
    else assert.deepEqual(hashes,JSON.parse(fs.readFileSync(golden)), 'Rendered HTML changed. Review the gallery before updating expected.json.');
  } finally {
    await browser.close();
    fs.rmSync(temp,{recursive:true,force:true});
  }
}
run().catch(error => {console.error(error); process.exitCode=1;});
