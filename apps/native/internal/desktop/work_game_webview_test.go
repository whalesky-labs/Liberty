//go:build workgamegui

package desktop

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"liberty.local/liberty/internal/application"
	"liberty.local/liberty/internal/domain"
	"liberty.local/liberty/internal/infrastructure/repositories/jobdb"
)

// Run only with -tags workgamegui in a desktop session. Cocoa owns the main thread.
func TestMain(m *testing.M) {
	var result atomic.Int32
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.WhenReady(func() { go func() { result.Store(int32(m.Run())); mygo.App.Quit() }() })
	if err := mygo.App.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(int(result.Load()))
}

func TestWorkGameWebView(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "scene.sqlite3")
	store, _, err := jobdb.OpenPrepared(ctx, path, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	var seconds atomic.Int64
	seconds.Store(time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC).Unix())
	now := func() time.Time { return time.Unix(seconds.Load(), 0).UTC() }
	for range 4 {
		if _, err = store.PetClaimCheckIn(ctx, domain.PersistedUTC(now())); err != nil {
			t.Fatal(err)
		}
		seconds.Add(86400)
	}
	before, err := store.PurchasePet(ctx, "wheat-seed", 1, domain.PersistedUTC(now()))
	if err != nil {
		t.Fatal(err)
	}
	w := &Workspace{view: &Meetings{Locale: "en-US"}}
	service := application.NewWork(store, now)
	mygo.RunOnMain(func() {
		w.main = mygo.NewWindow(mygo.WindowOptions{Width: 900, Height: 630, Title: "Liberty work scene test", Content: ui.View(func(c *ui.Context) {
			if w.workScenes != nil && w.workScenes.view != nil {
				w.workScenes.show(c)
			}
		})})
		w.AttachWork(service)
		w.navigate("/work-market")
		w.main.Invalidate()
	})
	defer mygo.RunOnMain(func() { w.workClient.Close(); w.main.Destroy() })
	var page *mygo.Page
	getPage := func() {
		t.Helper()
		mygo.RunOnMain(func() {
			page = nil
			if v := w.workScenes.view; v != nil {
				page = v.Page()
			}
		})
		if page == nil {
			t.Fatal("expected live work WebView")
		}
	}
	eval := func(expr string) (any, error) {
		c, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		return page.EvalContext(c, expr)
	}
	wait := func(expr string) {
		t.Helper()
		var last any
		var e error
		for until := time.Now().Add(12 * time.Second); time.Now().Before(until); time.Sleep(60 * time.Millisecond) {
			last, e = eval(expr)
			if last == true {
				return
			}
		}
		diag, _ := eval(`({title:document.title,heading:document.querySelector('h1')?.textContent,notice:document.querySelector('#notice')?.textContent,scene:typeof state==='undefined'?null:state.scene,ready:typeof world==='undefined'?null:world.ready,paused:typeof state==='undefined'?null:state.paused,busy:typeof state==='undefined'?null:state.busy,last:typeof state==='undefined'?null:state.last,action:document.querySelector('#act')?.textContent,field:[field.clientWidth,field.clientHeight],scale:[game.scale.width,game.scale.height],camera:world.cameras.main.worldView,zoom:world.cameras.main.zoom,loop:game.loop.running})`)
		t.Fatalf("timeout waiting for %s (value %v, error %v, page %v)", expr, last, e, diag)
	}
	click := func(expr string) {
		t.Helper()
		if _, e := eval(expr); e != nil {
			t.Fatal(e)
		}
	}
	openCard := func(key string) {
		t.Helper()
		mygo.RunOnMain(func() { w.navigate("/work-market"); w.main.Invalidate() })
		var ready bool
		for until := time.Now().Add(6 * time.Second); !ready; time.Sleep(20 * time.Millisecond) {
			mygo.RunOnMain(func() {
				ready = w.workScenes.view == nil && w.workClient.MarketState != nil && w.workClient.BusyKey == ""
			})
			if time.Now().After(until) {
				t.Fatal("market did not display its native cards")
			}
		}
		cardErr := fmt.Errorf("missing market card %s", key)
		mygo.RunOnMain(func() {
			cards := ui.NewTester(w.workMarket.View, 1440, 1000)
			for _, entry := range w.workClient.MarketState.Maps {
				if entry.ID == key {
					cardErr = cards.Click(entry.NameEn)
					break
				}
			}
			w.main.Invalidate()
		})
		if cardErr != nil {
			t.Fatal(cardErr)
		}
		getPage()
		wait(fmt.Sprintf(`world.ready && state.scene===%q && !state.busy && !state.challengeBusy && state.challenge?.phase!=='loading' && state.objects.length>0`, key))
		wait(`world.textures.get('painting').getSourceImage().width===1536 && world.textures.exists('dog1')`)
		wait(`world.map.stations.every(s=>{const dest=nearestTile(world.floor,...s.stand);return tileKey(dest)===tileKey(world.cell)||walkPath(world.cell,dest,world.floor).length>0})`)
		if key == "farm" {
			wait(`world.objects.filter(o=>o.texture?.key==='soil').length===3`)
		} else if key == "mine" {
			wait(`world.objects.filter(o=>o.texture?.key.startsWith('vein-')).length===3`)
		} else {
			wait(`world.objects.filter(o=>o.texture?.key==='pieces').map(o=>o.frame.name).sort().join(',')==='1,2,3'`)
		}
	}
	selectFirst := func() {
		t.Helper()
		click(`const first=state.objects.find(o=>o.slot===1);target.value=first.id;target.dispatchEvent(new Event('change'));`)
		wait(`selected()?.slot===1 && !act.disabled`)
	}
	openCard("farm")
	// The requesting page identity is independent of both URL and window.
	other, err := w.main.NewWebView(mygo.WebViewOptions{URL: workGameURL, Page: mygo.PageOptions{Untrusted: true}})
	if err != nil {
		t.Fatal(err)
	}
	farmPage := page
	page = other.Page()
	wait(`document.title==='Liberty' && (await fetch('state')).status===403`)
	other.Destroy()
	page = farmPage
	wait(`world.ready && state.seeds.length===8 && !state.busy && document.querySelector('#act').textContent==='Plant'`)
	img, err := page.WebView().CapturePage()
	if err != nil {
		t.Fatal(err)
	}
	pixels, err := png.Decode(bytes.NewReader(img))
	if err != nil {
		t.Fatal(err)
	}
	colors := map[uint32]bool{}
	for y := 0; y < pixels.Bounds().Dy()*3/4; y += 4 {
		for x := 0; x < pixels.Bounds().Dx(); x += 4 {
			r, g, b, _ := pixels.At(x, y).RGBA()
			colors[(r>>8)<<16|(g>>8)<<8|b>>8] = true
		}
	}
	if len(colors) < 50 {
		t.Fatal("game field is blank")
	}
	wait(`world.textures.exists('dog1') && world.textures.exists('wheat')`)
	selectFirst()
	click(`document.querySelector('#seed').value='wheat'; document.querySelector('#act').click()`)
	wait(`state.objects[0].status==='planted' && !state.busy`)
	openCard("farm")
	if !farmPage.WebView().IsDestroyed() {
		t.Fatal("returning to the cards kept the old farm page alive")
	}
	wait(`state.objects[0].status==='planted'`)
	advance := func(delta int64) { seconds.Add(delta); mygo.RunOnMain(w.workClient.RefreshRoute) }
	advance(150)
	wait(`document.querySelector('#act').textContent==='Water' && !state.busy`)
	click(`document.querySelector('#act').click()`)
	wait(`state.objects[0].status==='planted' && !state.busy`)
	advance(150)
	wait(`document.querySelector('#act').textContent==='Harvest' && !state.busy`)
	click(`document.querySelector('#act').click()`)
	wait(`state.objects[0].status==='empty' && state.notice.includes('Last harvest') && !state.busy`)
	for _, key := range []string{"factory", "mine", "convenience-store"} {
		openCard(key)
		if key == "mine" {
			click(`document.querySelector('#challenge-open').click()`)
			wait(`mineOpen && !document.querySelector('#mine-panel').hidden`)
			click(`document.querySelector('#mine-actions [data-action="start"]').click()`)
			wait(`state.mine?.round.phase==='playing' && !sending`)
			// Keyboard selection and native input share the same rule state.
			click(`field.dispatchEvent(new KeyboardEvent('keydown',{key:'ArrowUp',bubbles:true}));document.querySelector('#mine-actions [data-action="move"]').click()`)
			wait(`state.mine?.round.position===38 && state.mine.round.energy===17 && !sending`)
			mygo.RunOnMain(func() { w.workScenes.pause(true); w.workScenes.pause(false) })
			wait(`state.mine?.round.phase==='paused' && !state.paused && !state.challengeBusy`)
			click(`document.querySelector('#mine-actions [data-action="resume"]').click()`)
			wait(`state.mine?.round.phase==='playing' && !sending`)
			wait(`(async()=>{for(const [action,cell] of [['move',37],['mine',30],['takeCopper',30],['move',38],['move',39],['mine',32],['takeCopper',32],['move',38],['move',45],['extract',45]]){mineSelect(cell);await sendMine(action)}return state.mine.round.contract && state.mine.round.score===10})()`)
			wait(`document.querySelector('#mine-result').textContent.includes('Contract complete') && state.objects[0].status==='idle'`)
			wait(`Math.abs(game.scale.height-field.clientHeight)<2 && world.cameras.main.worldView.contains(288,335)`)
			wait(`(async()=>{await new Promise(resolve=>game.events.once('postrender',resolve));return true})()`)
			if output := os.Getenv("LIBERTY_MINE_CAPTURE"); output != "" {
				data, e := page.WebView().CapturePage()
				if e != nil {
					t.Fatal(e)
				}
				if e = os.WriteFile(output, data, 0600); e != nil {
					t.Fatal(e)
				}
			}
			click(`document.querySelector('#challenge-open').click()`)
			wait(`!mineOpen && !document.querySelector('#actions').hidden`)
		}
		selectFirst()
		click(`document.querySelector('#act').click()`)
		wait(`state.objects[0].status==='running' && !state.busy`)
		advance(86400)
		wait(`state.objects[0].status==='needsCare' && !state.busy`)
		click(`document.querySelector('#act').click()`)
		wait(`!document.querySelector('#round').hidden`)
		wait(`(async()=>{for(let i=0;i<12 && round;i++){await playPiece(round.steps[round.position])}return !round})()`)
		wait(`state.objects[0].status==='running' && !state.busy`)
		advance(86400)
		wait(`state.objects[0].status==='claimable' && !state.busy`)
		click(`document.querySelector('#act').click()`)
		wait(`state.objects[0].status==='idle' && state.notice.includes('Last reward') && !state.busy`)
	}

	for _, key := range []string{"farm", "convenience-store", "factory"} {
		openCard(key)
		click(`document.querySelector('#challenge-open').click()`)
		wait(`challengeOpen && !document.querySelector('#challenge-panel').hidden && !state.challengeBusy`)
		click(`document.querySelector('#challenge-actions [data-action="start"]').click()`)
		wait(`state.challenge?.id && !state.challengeBusy && !sending`)
		if key == "farm" {
			wait(`(async()=>{for(const [a,t,v] of [['plant',0,0],['plant',1,1],['water',0,0],['endDay',0,0],['harvest',0,0],['deliver',0,0],['plant',0,2],['water',0,0],['endDay',0,0],['harvest',1,0],['deliver',1,0],['water',0,0],['endDay',0,0],['water',0,0],['endDay',0,0],['harvest',0,0],['deliver',2,0],['endDay',0,0],['endDay',0,0]])await sendChallenge(a,t,v);return state.challenge.phase==='completed'&&state.challenge.score===15})()`)
		} else if key == "convenience-store" {
			wait(`(async()=>{await sendChallenge('open');for(let n=0;n<100 && state.challenge.phase==='playing';n++){const r=state.challenge.shop,c=r.customers.find(c=>c.status==='waiting');if(!c){await sendChallenge('wait');continue}const item=c.wants.findIndex((v,i)=>v>c.packed[i]);if(item<0)await sendChallenge('checkout',c.id);else if(!r.stock[item])await sendChallenge('restock',item);else await sendChallenge('pack',c.id,item)}return state.challenge.phase==='completed'&&state.challenge.shop.served===8})()`)
		} else {
			wait(`(async()=>{for(const [a,t,v] of [['press',13,0],['splitter',14,0],['assembler',20,1],['belt',26,0],['belt',27,0],['belt',28,0],['belt',29,3],['belt',23,3],['belt',16,0],['belt',15,0]])await sendChallenge(a,t,v);return state.challenge.factory.used===10})()`)
			wait(`(async()=>{for(let n=0;n<65 && state.challenge.phase==='playing';n++)await sendChallenge('step');return state.challenge.phase==='completed'&&state.challenge.factory.delivered.join(',')==='3,3'})()`)
		}
		wait(`state.challenge.records.length===1 && state.challenge.records[0].completions===1 && !state.challengeBusy`)
		wait(`(async()=>{await new Promise(resolve=>game.events.once('postrender',resolve));return true})()`)
		if directory := os.Getenv("LIBERTY_CHALLENGE_CAPTURE"); directory != "" {
			data, e := page.WebView().CapturePage()
			if e != nil {
				t.Fatal(e)
			}
			if e = os.WriteFile(filepath.Join(directory, "liberty-"+key+".png"), data, 0600); e != nil {
				t.Fatal(e)
			}
		}
		// A new page restores the committed result and challenge-book record.
		openCard(key)
		wait(`state.challenge?.records[0]?.completions===1 && state.challenge.phase==='completed' && !state.challengeBusy`)
		click(`document.querySelector('#challenge-open').click()`)
		wait(`challengeOpen`)
		wait(`(async()=>{await sendChallenge('start',0,0,1);await sendChallenge('pause');return state.challenge.phase==='paused'})()`)
		openCard(key)
		wait(`state.challenge?.phase==='paused' && state.challenge.level===1 && !state.challengeBusy`)
		mygo.RunOnMain(func() { w.view.Locale = "zh-CN"; w.workScenes.publish() })
		wait(`state.locale==='zh-CN'`)
		click(`document.querySelector('#challenge-open').click()`)
		wait(`challengeOpen && document.querySelector('#challenge-result').textContent.includes('已暂停')`)
		click(`document.querySelector('#challenge-actions [data-action="resume"]').click()`)
		wait(`state.challenge.phase!=='paused' && !state.challengeBusy && !sending`)
		if key == "farm" {
			click(`challengeSelect(0);document.querySelector('#challenge-actions [data-action="plant"][data-value="0"]').click()`)
			wait(`state.challenge.garden.plots[0].crop===0 && !state.challengeBusy`)
		} else if key == "convenience-store" {
			click(`document.querySelector('#challenge-actions [data-action="open"]').click()`)
			wait(`state.challenge.shop.customers[0].status==='waiting' && document.querySelector('#challenge-details').textContent.includes('当前订单') && !state.challengeBusy`)
		}
		wait(`Math.abs(game.scale.height-field.clientHeight)<2 && document.querySelector('#challenge-panel').scrollWidth<=document.querySelector('#controls').clientWidth`)
		wait(`(async()=>{await new Promise(resolve=>game.events.once('postrender',resolve));return true})()`)
		if directory := os.Getenv("LIBERTY_CHALLENGE_CAPTURE"); directory != "" {
			data, e := page.WebView().CapturePage()
			if e != nil {
				t.Fatal(e)
			}
			if e = os.WriteFile(filepath.Join(directory, "liberty-"+key+"-zh.png"), data, 0600); e != nil {
				t.Fatal(e)
			}
		}
		wait(`(async()=>{await sendChallenge('pause');return state.challenge.phase==='paused'})()`)
		mygo.RunOnMain(func() { w.view.Locale = "en-US"; w.workScenes.publish() })
	}
	mygo.RunOnMain(func() { w.workScenes.close(); w.workClient.Close() })
	if err = store.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := jobdb.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	farm, err := reopened.FarmState(ctx, now())
	if err != nil || len(farm.Harvests) != 1 || farm.Plots[0].Status != "empty" {
		t.Fatal("farm did not survive reopening", err)
	}
	saved, err := reopened.PetStore(ctx, domain.PersistedUTC(now()))
	if err != nil {
		t.Fatal(err)
	}
	quantity := func(s domain.PetStoreState, key string) int64 {
		for _, item := range s.Inventory {
			if item.ItemKey == key {
				return item.Quantity
			}
		}
		return 0
	}
	if quantity(before, "wheat-seed")-quantity(saved, "wheat-seed") != 1 || quantity(saved, "wheat-harvest-food")-quantity(before, "wheat-harvest-food") != 1 {
		t.Fatal("expected one seed consumed and one crop reward persisted")
	}
	want := before.Wallet.Balance + farm.Harvests[0].LPReward
	for _, key := range []string{"factory", "mine", "convenience-store"} {
		g, e := reopened.WorkGameState(ctx, key, now())
		if e != nil || len(g.Rewards) != 1 {
			t.Fatal("expected one reward for", key, e)
		}
		want += g.Rewards[0].LPReward
	}
	if saved.Wallet.Balance != want {
		t.Fatal("wallet differs from committed receipts")
	}
	b, _ := json.Marshal(farm.Harvests[0].Rewards)
	t.Logf("Captured %dx%d WebView; recovered one harvest %s, three job receipts and matching LP balance", pixels.Bounds().Dx(), pixels.Bounds().Dy(), b)
}
