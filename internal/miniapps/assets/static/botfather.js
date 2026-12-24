/* @BotFather mini app. Every change goes through /miniapps/api/botfather/,
   which calls the same service functions as the chat commands. */
(async function () {
  'use strict';

  var app = window.MiniApp;
  const tr=await window.appTranslator(app.initData,"../locale");
  var ui = window.UI;
  var h = ui.h;
  var API = '../api/botfather/';
  var limits = { bots: 20, name: 64, about: 120, description: 512, commands: 100, command_description: 256, inline_placeholder: 128, menu_button_text: 64, menu_button_url: 512 };

  function call(method, path, body) { return app.api(API, method, path, body); }
  function portrait(bot,big){
 const node=ui.avatar(bot.name,bot.id,big);
 if(bot.photo){const img=h('img',{src:bot.photo,alt:''});img.className='bot-portrait';node.replaceChildren(img)}
 return node;
 }
 function getBot(id) {
    return call('GET', 'bots/' + id).then(function (d) { if (d.limits) limits = d.limits; return d.bot; });
  }
  function fail(err) {
    app.HapticFeedback.notificationOccurred('error');
    return app.showAlert((err && err.message) || tr('Something went wrong. Please try again.'));
  }
  function soon() { ui.toast(tr('Not available on this server yet')); }

  /* ---------- home: my bots ---------- */

  function deploymentMessage(text){
    const result=/^(Deployed\. )?Validated \/start · (\d+) commands · (\d+) bytes · Monetization (true|false) · Mini App (true|false)( · Linux \/start passed)?$/.exec(text);
    if(!result)return tr(text);
    const state=v=>v==='true'?tr('Enabled'):tr('Unavailable');
    return [result[1]?tr('Deployed.'):'✓ /start',result[6]?'✓ /start':tr('Commands')+' · '+result[2],result[3]+' B',tr('Monetization')+' · '+state(result[4]),'Mini App · '+state(result[5])].filter((v,i,a)=>a.indexOf(v)===i).join('\n');
  }
  function hostedEditor(root,args) {
    root.classList.add('studio-screen','hosting-editor');
    const zip=!!args.zip;
    const mode=zip?'deployment':'commands';
    const path='bots/'+args.id+'/';
    const active=!!args.info.code && !!args.info.bundled===zip;
    const title=zip?tr('Deployment hosting'):tr('Command hosting');
    const format=zip?'ZIP':'JSON';
    const capacity=zip?Math.min(args.info.quota,64)+' MiB':'3,500 B';
    const allowed=!zip||!args.info.bundleAccess||args.info.bundleAccess==='allowed';
    root.append(ui.hero(zip?'apps':'slash',title,format+' · '+capacity));
    const file=h('input',{type:'file',accept:zip?'.zip':'.json',hidden:true});
    const deploy=h('button',{class:'btn block',text:zip?tr('Deploy package'):tr('Deploy commands'),disabled:true});
    const select=ui.row({icon:'upload',title:tr('Choose file'),sub:zip?'bot.json  /  main.py  /  main.js':'bot.json',cls:'link',chevron:true,onclick:()=>file.click()});
    const filename=select.querySelector('.row-sub');
    const settings=[];
    if(zip){
      const langs=[args.info.python?'Python':'',args.info.node?'Node.js':''].filter(Boolean);
      settings.push(ui.row({icon:'robot',title:langs.join(' · ')||'Python · Node.js',value:tr(langs.length&&args.info.run?'Enabled':'Unavailable')}));
      settings.push(ui.row({icon:'globe',title:'Mini App',value:'app/index.html'}));
    }else{
      settings.push(h('pre',{class:'hosted-example',text:JSON.stringify({Commands:{'/start':tr('Hello!')},Monetization:{Stars:5,GRAM:1}},null,2)}));
    }
    if(allowed)root.append(file,ui.list([select]));
    else root.append(ui.note(tr('Unavailable')));
    var report=ui.note('');report.style.whiteSpace='pre-line';report.setAttribute('role','status');
    file.onchange=function(){
      deploy.disabled=true;
      var selected=file.files[0];
      report.textContent='';
      report.className='note validation';
      if(!selected)return;
      filename.textContent=selected.name+' · '+Math.ceil(selected.size/1024)+' KiB';
      report.dataset.state='error';
      if(!selected.name.toLowerCase().endsWith(zip?'.zip':'.json')||selected.size>(zip?Math.min(args.info.quota,64)*1048576:3500)){report.textContent=tr('Check the file type and size.');return}
      report.dataset.state='busy';report.textContent=tr('Checking commands, payments and app files…');
      call('POST',path+'check-package?mode='+mode,selected).then(function(data){
        if(file.files[0]===selected){report.dataset.state='ok';report.textContent=deploymentMessage(data.message);deploy.disabled=false;}
      },function(err){if(file.files[0]===selected){report.dataset.state='error';report.textContent=tr(err.message);}});
    };
    deploy.onclick=function(){
      deploy.disabled=true;select.disabled=true;
      call('POST',path+'package?mode='+mode,file.files[0]).then(function(data){ui.pop();getBot(args.id).then(b=>args.update(b.hosted),fail);app.showAlert(deploymentMessage(data.message));},function(e){select.disabled=false;deploy.disabled=false;fail(e);});
    };
    if(allowed)root.append(report,deploy);
    if(args.info.code&&allowed)root.append(ui.note(tr('Deployment replaces the current setup.')));
    root.append(ui.sectionTitle(tr('Info')),ui.list(settings));
    if(!zip)root.append(ui.note(tr('One JSON file, up to 3,500 bytes. Include /start. Never include secrets.')));
    if(active)root.append(ui.sectionTitle(tr('Actions')),ui.list([ui.row({icon:'trash',cls:'danger',title:tr('Stop and remove'),onclick:async()=>{
      if(!await app.showConfirm(tr('Remove this bot deployment?'), tr('Remove'), true))return;
      call('POST',path+'hosted',{code:'off'}).then(r=>{args.update(r.hosted);ui.pop();app.showAlert(r.message)},fail);
    }})]));
  }
  function home(root) {
    root.appendChild(ui.hero('robot', 'BotFather',
      tr('BotFather is the one bot to rule them all. Use it to create new bot accounts and manage your existing bots.')));
    var input = h('input', { type: 'search', placeholder: tr('Search'), 'aria-label': tr('Search bots') });
    var search = h('label', { class: 'search' }, [ui.icon('search', ''), input]);
    var content = h('div');
    root.appendChild(search);
    root.appendChild(content);
    ui.load(content, function () { return call('GET', 'bots'); }, function (data) {
      if (data.limits) limits = data.limits;
      var bots = data.bots || [];
      var listEl = ui.list([]);
      var createRow = ui.row({
        icon: 'plus', title: tr('Create a New Bot'), cls: 'link',
        onclick: function () {
          if (bots.length >= limits.bots) {
            fail({ message: tr('That I cannot do. You have reached the limit of ') + limits.bots + tr(' bots per account.') });
            return;
          }
          ui.push(newBotName, {});
        }
      });
      function draw() {
        var q = input.value.trim().toLowerCase().replace(/^@/, '');
        listEl.textContent = '';
        listEl.appendChild(createRow);
        var shown = 0;
        bots.forEach(function (b) {
          if (q && b.name.toLowerCase().indexOf(q) < 0 && b.username.toLowerCase().indexOf(q) < 0) return;
          shown++;
          listEl.appendChild(ui.row({
            avatar: portrait(b), title: b.name, sub: '@' + b.username, chevron: true,
            onclick: function () { ui.push(botPage, { id: b.id }); }
          }));
        });
        if (q && !shown) listEl.appendChild(ui.row({ title: tr('No bots match “') + input.value.trim() + '”', cls: 'disabled' }));
      }
      input.addEventListener('input', draw);
      content.appendChild(ui.sectionTitle(tr('My bots')));
      content.appendChild(listEl);
      content.appendChild(ui.note(bots.length
        ? ui.plural(bots.length, 'bot', 'bots') + ' of ' + limits.bots + tr('. Tap a bot to manage it.')
        : tr('You don’t have any bots yet. Create one to get a token for the Bot API.')));
      draw();
    });
  }

  /* ---------- new bot: name, then username ---------- */

  function newBotName(root, args) {
    root.appendChild(ui.hero('plus', tr('New Bot'), tr('Alright, a new bot. How are we going to call it? Please choose a name for your bot.')));
    var name = ui.field({ value: args.name || '', placeholder: tr('Bot name'), max: limits.name, oninput: update });
    root.appendChild(ui.list([name]));
    root.appendChild(ui.note(tr('The name is shown in chats and in the bot’s profile. You can change it later.')));
    function valid() {
      var n = Array.from(name.input.value.trim()).length;
      return n > 0 && n <= limits.name;
    }
    // field() calls oninput once while building, before `name` is assigned.
    function update() { if (name) app.MainButton.setParams({ is_active: valid() }); }
    ui.mainButton(tr('Next'), function () {
      if (!valid()) return;
      app.HapticFeedback.impactOccurred('light');
      ui.push(newBotUsername, { name: name.input.value.trim() });
    }, { disabled: !valid() });
    name.input.focus();
  }

  function newBotUsername(root, args) {
    root.appendChild(ui.hero('robot', args.name,
      'Good. Now let’s choose a username for your bot. It must end in “bot”. Like this, for example: TetrisBot or tetris_bot.'));
    var check = h('div', { class: 'check' });
    var timer = null;
    var seq = 0;
    var username = ui.field({
      placeholder: 'username', prefix: '@', autocomplete: false,
      oninput: function (value) {
        clearTimeout(timer);
        check.textContent = '';
        check.className = 'check';
        var v = value.trim().replace(/^@/, '');
        if (!v) return;
        timer = setTimeout(function () {
          var mine = ++seq;
          call('GET', 'username?username=' + encodeURIComponent(v)).then(function (res) {
            if (mine !== seq) return;
            check.className = 'check ' + (res.ok ? 'ok' : 'bad');
            check.textContent = res.ok ? '@' + v + tr(' is available.') : res.message;
          }, function () { /* the create call reports it */ });
        }, 450);
      }
    });
    root.appendChild(ui.list([username]));
    root.appendChild(check);
    root.appendChild(ui.note('5–32 characters: Latin letters, digits and underscores, starting with a letter. Reserved and taken names are refused.'));
    ui.mainButton(tr('Create Bot'), function () {
      var v = username.input.value.trim().replace(/^@/, '');
      if (!v) return;
      ui.busy(true);
      call('POST', 'bots', { name: args.name, username: v }).then(function (res) {
        ui.busy(false);
        app.HapticFeedback.notificationOccurred('success');
        ui.reset(home, {});
        ui.push(botCreated, { bot: res.bot, token: res.token });
      }, function (err) {
        ui.busy(false);
        check.className = 'check bad';
        check.textContent = err.message;
        if (err.code === 'NAME_INVALID') { ui.pop(); }
        fail(err);
      });
    });
    username.input.focus();
  }

  function botCreated(root, args) {
    var bot = args.bot;
    root.appendChild(h('div', { class: 'profile' }, [portrait(bot,true),
      h('div', { class: 'profile-name', text: tr('Done!') }),
      h('div', { class: 'profile-username', text: tr('Congratulations on your new bot @') + bot.username + '.' })]));
    root.appendChild(tokenBox(args.token, false));
    root.appendChild(h('div', { class: 'btn-row' }, [
      h('button', { class: 'btn', type: 'button', text: tr('Copy Token'), onclick: function () { copy(args.token); } })
    ]));
    root.appendChild(ui.note(tr('Use this token to access the HTTP API. Keep your token secure and store it safely, it can be used by anyone to control your bot.')));
    ui.mainButton(tr('Open Bot Settings'), function () { ui.replace(botPage, { id: bot.id }); });
  }

  /* ---------- bot page ---------- */

  function copy(text) {
    app.copyText(text).then(function (ok) {
      if (ok) { app.HapticFeedback.notificationOccurred('success'); ui.toast(tr('Copied to clipboard')); } else { ui.toast(tr('Could not copy. Select the token to copy it.')); }
    });
  }
  function tokenBox(token, masked) {
    var code = h('code', { text: token || tr('No token') });
    var box = h('div', { class: 'token' + (masked ? ' masked' : ''), role: 'button', tabindex: '0', title: tr('Tap to show or hide the token') }, [ui.icon('keyhole', ''), code]);
    box.addEventListener('click', function () { box.classList.toggle('masked'); app.HapticFeedback.selectionChanged(); });
    box.setToken = function (t) { code.textContent = t; };
    return box;
  }

  function botPage(root, args) {
    ui.load(root, function () { return getBot(args.id); }, function (bot) {
      root.appendChild(h('div', { class: 'profile' }, [portrait(bot,true),
        h('div', { class: 'profile-name', text: bot.name }),
        h('div', { class: 'profile-username', text: '@' + bot.username })]));
      var token = bot.token;
      var box = tokenBox(token, true);
      root.appendChild(box);
      root.appendChild(h('div', { class: 'btn-row' }, [
        h('button', { class: 'btn', type: 'button', text: tr('Copy'), onclick: function () { copy(token); } }),
        h('button', {
          class: 'btn danger', type: 'button', text: tr('Revoke'), onclick: function () {
            app.showConfirm(tr('Revoke the token of @') + bot.username + tr('? The old token stops working immediately and the bot’s sessions are logged out.'), tr('Revoke'), true).then(function (ok) {
              if (!ok) return;
              call('POST', 'bots/' + bot.id + '/revoke', {}).then(function (res) {
                token = res.token;
                box.setToken(token);
                box.classList.remove('masked');
                app.HapticFeedback.notificationOccurred('success');
                if (res.warning) app.showAlert(res.warning); else ui.toast(tr('Token revoked. Here is the new one.'));
              }, fail);
            });
          }
        })
      ]));
      var apiNote = tr('Access the API using this token. Keep your token secure and store it safely, anyone can use it to control your bot.');
      if (bot.bot_api_url) apiNote += tr(' Bot API on this server: ') + bot.bot_api_url + '/bot<token>/<method>.';
      root.appendChild(ui.note(apiNote));

      root.appendChild(ui.sectionTitle(tr('Settings')));
      root.appendChild(ui.list([
        ui.row({ icon: 'info', title: tr('Edit Info'), chevron: true, onclick: function () { ui.push(editInfo, { id: bot.id }); } }),
        ui.row({ icon: 'slash', title: tr('Commands'), value: bot.commands.length ? String(bot.commands.length) : tr('None'), chevron: true, onclick: function () { ui.push(commands, { id: bot.id }); } }),
        ui.row({ icon: 'apps', title: tr('Mini Apps'), value: bot.menu_button.type === 'web_app' ? 'On' : tr('Off'), chevron: true, onclick: function () { ui.push(miniApps, { id: bot.id }); } }),
        ui.row({ icon: 'sliders', title: tr('Bot Settings'), chevron: true, onclick: function () { ui.push(botSettings, { id: bot.id }); } }),
        ui.row({
          icon: 'key', title: tr('Login Widget'), value: 'In chat', chevron: true, onclick: function () {
            app.showAlert(tr('Login with this server for websites and apps is set up in the chat with @BotFather: send /setlogin, then /logininfo to see the configuration.'));
          }
        }),
        ui.row({ icon: 'game', title: tr('Games'), badge: tr('Soon'), badgeMuted: true, cls: 'disabled', onclick: soon })
      ]));

      var panel=h('div',{class:'studio-screen hosting-panel'});
      root.appendChild(panel);
      function showHosting(info) {
        panel.replaceChildren(ui.sectionTitle(tr('Serverless')));
        const access=info.bundleAccess||'allowed';
        const canOpen=zip=>info.available&&(!zip||access==='allowed'||info.bundled);
        const state=info.available?access:info.access;
        const rows=[false,true].map(zip=>{
          const permitted=info.available&&(!zip||access==='allowed');
          const running=info.code&&!!info.bundled===zip;
          return ui.row({
            icon:zip?'apps':'robot',title:tr(zip?'Deployment hosting':'Command hosting'),
            sub:tr(zip?'ZIP · Code, dependencies and Mini Apps':'Single JSON file'),
            value:running?tr('Running'):permitted?tr('Set up'):null,
            right:!running&&!permitted?ui.icon('lock'):null,
            chevron:canOpen(zip),onclick:canOpen(zip)?()=>ui.push(hostedEditor,{id:bot.id,info,zip,update:showHosting}):null
          });
        });
        if(state==='request'){
          const request=ui.row({icon:'plus',cls:'link hosting-request',title:tr('Request hosting'),onclick:async()=>{
            if(request.disabled)return;
            request.disabled=true;
            request.setAttribute('aria-busy','true');
            try{
              const result=await call('POST','bots/'+bot.id+'/request-hosting',{});
              const updated=await getBot(bot.id);
              showHosting(updated.hosted);
              if((updated.hosted.available?updated.hosted.bundleAccess:updated.hosted.access)==='request')app.showAlert(tr(result.message));
            }catch(err){
              request.disabled=false;
              request.removeAttribute('aria-busy');
              fail(err);
            }
          }});
          rows.push(request);
        }else if(state==='pending'){
          const pending=ui.row({icon:'clock',cls:'hosting-pending',title:tr('Pending')});
          pending.setAttribute('role','status');
          rows.push(pending);
        }
        rows.push(ui.row({
          icon:'apps',title:tr('Connect Mini App'),sub:tr('Open an HTTPS URL from the bot menu'),
          value:bot.menu_button.type==='web_app'?tr('Connected'):null,chevron:true,
          onclick:()=>ui.push(menuButton,{id:bot.id,connect:true,updated:button=>{
            bot.menu_button=button;
            showHosting(info);
          }})
        }));
        const group=ui.list(rows);
        group.classList.add('hosting-options');
        panel.appendChild(group);
        if(info.mini)panel.appendChild(ui.note(tr('Mini App deployed · Open app in the bot menu')));
        panel.appendChild(ui.sectionTitle(tr('Monetization')));
        panel.appendChild(ui.list([
          ui.row({icon:'coin',title:tr('Payments'),value:info.stars || info.gram ? tr('Enabled') : tr('Unavailable')}),
          ui.row({icon:'star',title:'Stars',value:info.stars ? info.stars+' Stars' : tr('Unavailable')}),
          ui.row({icon:'coin',title:'GRAM',value:info.gram ? info.gram+' GRAM' : tr('Unavailable')})
        ]));
        if(info.available)panel.appendChild(ui.note(tr('Add Monetization to your program to accept Stars or local GRAM.')));
        else if(state!=='request'&&state!=='pending')panel.appendChild(ui.note(tr('Unavailable')));
      }
      showHosting(bot.hosted || {});

      root.appendChild(ui.sectionTitle(tr('Actions')));
      root.appendChild(ui.list([
        ui.row({ icon: 'transfer', title: tr('Transfer Ownership'), badge: tr('Soon'), badgeMuted: true, cls: 'disabled', onclick: soon }),
        ui.row({
          icon: 'trash', title: tr('Delete Bot'), cls: 'danger', onclick: function () {
            app.showConfirm(tr('Delete @') + bot.username + tr('? This cannot be undone: the token stops working and every session of the bot is terminated.'), tr('Delete'), true).then(function (ok) {
              if (!ok) return;
              call('POST', 'bots/' + bot.id + '/delete', { confirm: bot.username }).then(function () {
                app.HapticFeedback.notificationOccurred('success');
                ui.toast('@' + bot.username + tr(' has been deleted.'));
                ui.reset(home, {});
              }, fail);
            });
          }
        })
      ]));
    });
  }

  /* ---------- edit info ---------- */

  function editInfo(root, args) {
    ui.load(root, function () { return getBot(args.id); }, function (bot) {
      root.classList.add('studio-screen','edit-profile');
      const preview=h('button',{class:'profile-photo',type:'button','aria-label':tr('Set New Photo'),onclick:()=>picker.click()},[portrait(bot,true)]);
      preview.append(ui.icon('camera','photo-camera'));
      const identity=h('div',{class:'profile-username',text:'@'+bot.username});
      const photoAction=h('button',{class:'photo-action',type:'button',text:tr('Set New Photo'),onclick:()=>picker.click()});
      root.append(h('div',{class:'profile'},[preview,photoAction,identity]));
      var picker=h('input',{type:'file',accept:'image/jpeg,image/png,image/webp',hidden:true});
      picker.onchange=function(){
        var file=picker.files[0];if(!file)return;
        if(file.size>5242880)return app.showAlert(tr('Choose an image under 5 MiB.'));
        ui.busy(true);
        call('POST','bots/'+bot.id+'/avatar',file).then(function(data){bot.photo=data.photo;
          ui.busy(false);var img=h('img',{src:URL.createObjectURL(file),width:88,height:88,alt:'New bot photo'});
          img.style.borderRadius='50%';img.style.objectFit='cover';img.onload=function(){URL.revokeObjectURL(img.src)};
          preview.replaceChildren(img,ui.icon("camera","photo-camera"));ui.toast(tr('Profile photo updated.'));
        },function(err){ui.busy(false);fail(err)});
      };
      root.appendChild(picker);
      var name = ui.field({ value: bot.name, placeholder: tr('Name'), max: limits.name });
      var about = ui.field({ value: bot.about, placeholder: tr('About (optional)'), max: limits.about, multiline: true, rows: 2 });
      var desc = ui.field({ value: bot.description, placeholder: tr('Description (optional)'), max: limits.description, multiline: true, rows: 4 });
      root.appendChild(ui.sectionTitle(tr('Edit Info')));
      root.appendChild(ui.list([ui.labeled(name,tr('Name')),ui.labeled(about,tr('About (optional)'))]));
      root.appendChild(ui.note(tr('People will see the about text on the bot’s profile page and when the bot is shared.')));
      root.appendChild(ui.sectionTitle(tr('Description')));
      root.appendChild(ui.list([desc]));
      root.appendChild(ui.note(tr('People will see this in the chat with the bot, under “What can this bot do?”.')));
      root.appendChild(ui.sectionTitle(tr('Usernames')));
      var names=bot.names || [bot.username], list=h('div');
      root.appendChild(list);
      function submitNames(body,done){
        ui.busy(true);
        call('POST','bots/'+bot.id+'/names',body).then(function(result){ui.busy(false);if(done)done();app.showAlert(result.message);},function(err){ui.busy(false);app.showAlert(err.message||tr('Could not save.'));});
      }
      function renderNames(){
        list.textContent='';
        identity.textContent='@'+(names[0]||bot.username);
        list.appendChild(ui.list(names.map(function(n,i){return ui.row({icon:'link',title:'@'+n,value:i?tr('Move up ↑'):tr('Primary'),onclick:!i?null:function(){
          if(!i)return;
          var order=names.slice();order.splice(i,1);order.splice(i-1,0,n);
          submitNames({order:order},function(){names=order;renderNames();});
        }});})));
      }
      renderNames();
      var extra=ui.field({prefix:'@',placeholder:tr('Additional username'),max:32});
      root.appendChild(ui.list([extra,ui.row({icon:'star',cls:'link',title:tr('Buy via PremiumBot'),chevron:true,onclick:function(){var value=extra.input.value.trim();if(value)submitNames({name:value});else extra.input.focus();}})]));
      root.appendChild(ui.note(tr('Review the Stars price in PremiumBot before paying. Reopen Edit Info after payment.')));
      ui.mainButton(tr('Update'), function () {
        var body = {};
        if (name.input.value.trim() !== bot.name) body.name = name.input.value.trim();
        if (about.input.value.trim() !== bot.about) body.about = about.input.value.trim();
        if (desc.input.value.trim() !== bot.description) body.description = desc.input.value.trim();
        if (!Object.keys(body).length) { ui.pop(); return; }
        ui.busy(true);
        call('POST', 'bots/' + bot.id + '/info', body).then(function () {
          ui.busy(false);
          app.HapticFeedback.notificationOccurred('success');
          ui.toast(tr('Bot info updated.'));
          ui.pop();
        }, function (err) { ui.busy(false); fail(err); });
      });
    });
  }

  /* ---------- commands ---------- */

  function commands(root, args) {
    ui.load(root, function () { return getBot(args.id); }, function (bot) {
      root.appendChild(ui.hero('slash', tr('Commands'),
        tr('A command is a simple /keyword that tells the bot what to do. People see the list when they type “/” in the chat with the bot.')));
      root.appendChild(ui.sectionTitle(tr('List')));
      var rows = [ui.row({
        title: tr('Add a Command'), cls: 'link', onclick: function () {
          if (bot.commands.length >= limits.commands) { fail({ message: tr('A bot can have at most ') + limits.commands + ' commands.' }); return; }
          ui.push(commandEdit, { bot: bot, index: -1 });
        }
      })];
      bot.commands.forEach(function (c, i) {
        rows.push(ui.row({
          titleNode: h('span', null, [h('span', { class: 'cmd', text: '/' + c.command }), c.description]),
          chevron: true, onclick: function () { ui.push(commandEdit, { bot: bot, index: i }); }
        }));
      });
      root.appendChild(ui.list(rows));
      root.appendChild(ui.note(bot.commands.length
        ? ui.plural(bot.commands.length, 'command', 'commands') + ' of ' + limits.commands + tr('. Changes are visible to everyone right away.')
        : tr('The bot has no commands yet.')));
    });
  }

  function commandEdit(root, args) {
    var bot = args.bot;
    var editing = args.index >= 0 ? bot.commands[args.index] : null;
    root.appendChild(ui.hero('slash', editing ? '/' + editing.command : tr('New Command'),
      tr('Commands use 1–32 lowercase Latin letters, digits and underscores.')));
    var cmd = ui.field({ value: editing ? editing.command : '', placeholder: 'command', prefix: '/', autocomplete: false, max: 32 });
    var desc = ui.field({ value: editing ? editing.description : '', placeholder: tr('Description'), max: limits.command_description });
    root.appendChild(ui.list([cmd, desc]));
    function save(list) {
      ui.busy(true);
      return call('POST', 'bots/' + bot.id + '/commands', { commands: list }).then(function () {
        ui.busy(false);
        app.HapticFeedback.notificationOccurred('success');
        ui.pop();
      }, function (err) { ui.busy(false); fail(err); });
    }
    if (editing) {
      root.appendChild(h('div', { class: 'section-title' }));
      root.appendChild(ui.list([ui.row({
        icon: 'trash', title: tr('Delete Command'), cls: 'danger', onclick: function () {
          app.showConfirm(tr('Delete /') + editing.command + '?', tr('Delete'), true).then(function (ok) {
            if (!ok) return;
            save(bot.commands.filter(function (_, i) { return i !== args.index; }));
          });
        }
      })]));
    }
    ui.mainButton(tr('Save'), function () {
      var item = { command: cmd.input.value.trim().replace(/^\//, '').toLowerCase(), description: desc.input.value.trim() };
      if (!item.command || !item.description) { fail({ message: tr('Enter both the command and its description.') }); return; }
      var list = bot.commands.slice();
      var dup = list.some(function (c, i) { return c.command === item.command && i !== args.index; });
      if (dup) { fail({ message: '/' + item.command + tr(' is already in the list.') }); return; }
      if (editing) list[args.index] = item; else list.push(item);
      save(list);
    });
    cmd.input.focus();
  }

  /* ---------- mini apps ---------- */

  function miniApps(root, args) {
    ui.load(root, function () { return getBot(args.id); }, function (bot) {
      root.appendChild(ui.hero('apps', tr('Mini Apps'),
        tr('Use JavaScript to build interfaces that open right inside the app. A mini app is a web page your bot shows in a panel.')));
      var mbOn = bot.menu_button.type === 'web_app';
      var main = bot.main_app && bot.main_app.active;
      root.appendChild(ui.list([
        ui.row({ title: tr('Menu Button'), value: mbOn ? bot.menu_button.text : tr('Disabled'), chevron: true, onclick: function () { ui.push(menuButton, { id: bot.id }); } }),
        ui.row({ title: tr('Main App'), value: main ? tr('Enabled') : tr('Disabled') })
      ]));
      root.appendChild(ui.note(main
        ? tr('The main app opens ') + bot.main_app.url + tr(' from the bot’s profile and its menu button.')
        : 'The main app follows the menu button: give the menu button an https:// URL to enable it.'));
      root.appendChild(ui.sectionTitle(tr('Direct Links')));
      root.appendChild(ui.list([ui.row({ icon: 'plus', title: tr('Create Direct Link'), badge: tr('Soon'), badgeMuted: true, cls: 'disabled', onclick: soon })]));
      root.appendChild(ui.note(tr('Named direct links to mini apps are not available on this server yet.')));
    });
  }

  function menuButton(root, args) {
    ui.load(root, function () { return getBot(args.id); }, function (bot) {
      var on = bot.menu_button.type === 'web_app' || !!args.connect;
      root.appendChild(ui.hero('apps', tr('Menu Button'), tr('The menu button sits next to the message field in the chat with @') + bot.username + tr(' and opens your mini app.')));
      var text = ui.field({ value: bot.menu_button.text || tr('Open'), placeholder: tr('Button text'), max: limits.menu_button_text });
      var url = ui.field({ value: bot.menu_button.url || '', placeholder: 'https://example.com/app', autocomplete: false, type: 'url' });
      var fields = ui.list([text, url]);
      function toggle(v) { on = v; fields.hidden = !on; }
      root.appendChild(ui.list([ui.row({ title: tr('Open a Mini App'), right: ui.switchControl(on, toggle) })]));
      root.appendChild(h('div', { class: 'section-title' }));
      root.appendChild(fields);
      root.appendChild(ui.note('Off: the button shows the bot’s commands. On: it opens the URL, which must start with https://.'));
      toggle(on);
      ui.mainButton(tr('Save'), function () {
        var body = on ? { type: 'web_app', text: text.input.value.trim(), url: url.input.value.trim() } : { type: 'default' };
        ui.busy(true);
        call('POST', 'bots/' + bot.id + '/menu-button', body).then(function () {
          ui.busy(false);
          app.HapticFeedback.notificationOccurred('success');
          if(args.updated) args.updated(body);
          ui.toast(tr('Menu button updated.'));
          ui.pop();
        }, function (err) { ui.busy(false); fail(err); });
      });
    });
  }

  /* ---------- bot settings ---------- */

  function setSetting(bot, body, control) {
    app.HapticFeedback.selectionChanged();
    return call('POST', 'bots/' + bot.id + '/settings', body).then(function () {
      ui.toast(tr('Saved.'));
    }, function (err) {
      if (control) control.checked = !control.checked;
      fail(err);
    });
  }

  function botSettings(root, args) {
    ui.load(root, function () { return getBot(args.id); }, function (bot) {
      root.appendChild(ui.sectionTitle(tr('Mode Settings')));
      root.appendChild(ui.list([ui.row({
        title: tr('Inline Mode'), value: bot.inline_placeholder ? 'On' : tr('Off'), chevron: true,
        onclick: function () { ui.push(inlineMode, { id: bot.id }); }
      })]));
      root.appendChild(ui.note(tr('Allows the bot to be invoked in any chat by typing @') + bot.username + tr(' at the start of a message.')));
      root.appendChild(h('div', { class: 'section-title' }));
      root.appendChild(ui.list([ui.row({
        title: tr('Allow Groups'), right: ui.switchControl(bot.join_groups, function (v, el) { setSetting(bot, { join_groups: v }, el); })
      })]));
      root.appendChild(ui.note(tr('Lets people add the bot to groups. Off: group invitations are blocked.')));
      root.appendChild(h('div', { class: 'section-title' }));
      root.appendChild(ui.list([ui.row({
        title: tr('Group Privacy'), right: ui.switchControl(bot.privacy, function (v, el) { setSetting(bot, { privacy: v }, el); })
      })]));
      root.appendChild(ui.note(tr('On: in groups the bot only receives messages that start with “/” or mention it. Off: it receives every message.')));
    });
  }

  function inlineMode(root, args) {
    ui.load(root, function () { return getBot(args.id); }, function (bot) {
      var on = !!bot.inline_placeholder;
      var geo = !!bot.inline_geo;
      var placeholder = ui.field({ value: bot.inline_placeholder, placeholder: tr('Placeholder, e.g. Search GIFs…'), max: limits.inline_placeholder });
      var geoSwitch = ui.switchControl(geo, function (v) { geo = v; });
      var details = h('div', null, [
        h('div', { class: 'section-title' }), ui.list([placeholder]),
        ui.note(tr('People see this placeholder when they type @') + bot.username + tr(' in the message field.')),
        h('div', { class: 'section-title' }), ui.list([ui.row({ title: tr('Location Requests'), right: geoSwitch })]),
        ui.note(tr('Ask people for their location with each inline query.'))
      ]);
      function toggle(v) { on = v; details.hidden = !on; }
      root.appendChild(ui.sectionTitle(tr('Inline Mode')));
      root.appendChild(ui.list([ui.row({ title: tr('Inline Mode'), right: ui.switchControl(on, toggle) })]));
      root.appendChild(details);
      toggle(on);
      ui.mainButton(tr('Save'), function () {
        var text = placeholder.input.value.trim();
        if (on && !text) { fail({ message: tr('Enter a placeholder to turn inline mode on.') }); return; }
        ui.busy(true);
        call('POST', 'bots/' + bot.id + '/settings', { inline_placeholder: on ? text : '', inline_geo: on && geo }).then(function () {
          ui.busy(false);
          app.HapticFeedback.notificationOccurred('success');
          ui.toast(on ? tr('Inline mode is on.') : tr('Inline mode is off.'));
          ui.pop();
        }, function (err) { ui.busy(false); fail(err); });
      });
    });
  }

  /* ---------- start ---------- */

  // start_param deep links: newbot, bot_<id>, bot_<id>_<info|commands|apps|settings|inline|menu>.
  var screens = { info: editInfo, commands: commands, apps: miniApps, settings: botSettings, inline: inlineMode, menu: menuButton };
  ui.start(home, {});
  var sp = (app.initDataUnsafe.start_param || '').toLowerCase();
  var m = /^bot_(\d+)(?:_([a-z]+))?$/.exec(sp);
  if (sp === 'newbot') {
    ui.push(newBotName, {});
  } else if (m) {
    ui.push(botPage, { id: m[1] });
    if (m[2] && screens[m[2]]) ui.push(screens[m[2]], { id: m[1] });
  }
  if (!app.initData) {
    document.getElementById('app').prepend(ui.note(tr('Open this mini app from the chat with @BotFather.'), 'warn'));
  }
})();
