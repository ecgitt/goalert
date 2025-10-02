package sources

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gotd/td/tg"
	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/phntom/goalert/internal/bot"
	"github.com/phntom/goalert/internal/district"
	"github.com/stretchr/testify/assert"
	"log"
)

// MockBot for capturing submitted messages
type MockBot struct {
	bot.Bot
	SubmittedMessages []*bot.Message
	Client            *model.Client4   // Added to satisfy Bot struct if it has it
	Channels          []*model.Channel // Added to satisfy Bot struct if it has it
}

var jerusalem *time.Location

func init() {
	var err error
	jerusalem, err = time.LoadLocation("Asia/Jerusalem")
	if err != nil {
		log.Fatalf("Failed to load Asia/Jerusalem location: %v", err)
	}
}

func (m *MockBot) SubmitMessage(msg *bot.Message) {
	m.SubmittedMessages = append(m.SubmittedMessages, msg)
}

func (m *MockBot) Register()                                       {}
func (m *MockBot) AwaitMessage()                                   {}
func (m *MockBot) DirectMessage(post *model.Post, language string) {}

// var jerusalem = time.FixedZone("IST", 2*60*60) // Replaced by init()

var tests []struct { // Declare tests variable
	name             string
	now              time.Time
	text             string
	overrideCategory string
	wantErr          bool
	expectedCategory string
	expectedCities   []string
}

func init() {
	var err error
	jerusalem, err = time.LoadLocation("Asia/Jerusalem")
	if err != nil {
		log.Fatalf("Failed to load Asia/Jerusalem location: %v", err)
	}

	// Initialize tests after jerusalem is loaded
	tests = []struct {
		name             string
		now              time.Time
		text             string
		overrideCategory string
		wantErr          bool
		expectedCategory string
		expectedCities   []string
	}{
		{
			name: "Regular rocket alert - Valid",
			now:  time.Date(2024, 10, 10, 11, 19, 30, 0, jerusalem),
			text: `🚨 ירי רקטות וטילים (10/10/2024) 11:19

אזור קו העימות
מטולה (מיידי)

היכנסו למרחב המוגן ושהו בו למשך 10 דקות.
להנחיות המלאות - https://www.oref.org.il/heb/life-saving-guidelines/rocket-and-missile-attacks`,
			overrideCategory: "",
			wantErr:          false,
			expectedCategory: "rockets",
			expectedCities:   []string{"מטולה"},
		},
		// --- Regular Alerts (90s expiration) ---
		{
			name: "Regular Alert - Valid (under 90s)",
			now:  time.Date(2024, 10, 10, 11, 20, 29, 0, jerusalem), // PubDate 11:19, 89s diff
			text: `🚨 ירי רקטות וטילים (10/10/2024) 11:19

אזור קו העימות
מטולה (מיידי)

היכנסו למרחב המוגן ושהו בו למשך 10 דקות.`,
			overrideCategory: "",
			wantErr:          false,
			expectedCategory: "rockets",
			expectedCities:   []string{"מטולה"},
		},
		{
			name: "Regular Alert - Expired (just over 90s)",
			now:  time.Date(2024, 10, 10, 11, 20, 31, 0, jerusalem), // PubDate 11:19, 91s diff
			text: `🚨 ירי רקטות וטילים (10/10/2024) 11:19

אזור קו העימות
מטולה (מיידי)

היכנסו למרחב המוגן ושהו בו למשך 10 דקות.`,
			overrideCategory: "",
			wantErr:          true, // Should be expired by 90s rule
		},
		{
			name: "Regular Alert - Expired (121s diff, previously NOT expired by 300s blanket rule)",
			now:  time.Date(2024, 10, 10, 11, 21, 1, 0, jerusalem), // PubDate 11:19, 121s diff
			text: `🚨 ירי רקטות וטילים (10/10/2024) 11:19

אזור קו העימות
מטולה (מיידי)

היכנסו למרחב המוגן ושהו בו למשך 10 דקות.
להנחיות המלאות - https://www.oref.org.il/heb/life-saving-guidelines/rocket-and-missile-attacks`,
			overrideCategory: "",
			wantErr:          true, // Now expired by 90s rule
		},
		{
			name: "Regular Alert - Expired (299s diff, previously NOT expired by 300s blanket rule)",
			now:  time.Date(2024, 10, 10, 11, 4, 59, 0, jerusalem), // PubDate 11:00, 299s diff
			text: `🚨 ירי רקטות וטילים (10/10/2024) 11:00

אזור קו העימות
מטולה (מיידי)

היכנסו למרחב המוגן ושהו בו למשך 10 דקות.
להנחיות המלאות - https://www.oref.org.il/heb/life-saving-guidelines/rocket-and-missile-attacks`,
			overrideCategory: "",
			wantErr:          true, // Now expired by 90s rule
		},
		// --- Early Alerts (300s expiration) ---
		{
			name:             "Early Alert - Valid (under 90s)",                // Still valid under 300s
			now:              time.Date(2024, 10, 10, 12, 0, 30, 0, jerusalem), // PubDate 12:00, 30s diff
			text:             `(10/10/2024) 12:00 התרעה מוקדמת: בדקות הקרובות צפויות להתקבל התרעות באזורך.`,
			overrideCategory: "rockets",
			wantErr:          false,
			expectedCategory: "rockets",
			expectedCities:   []string{},
		},
		{
			name:             "Early Alert - Valid (over 90s, under 300s)",
			now:              time.Date(2024, 10, 10, 12, 2, 30, 0, jerusalem), // PubDate 12:00, 150s diff
			text:             `(10/10/2024) 12:00 התרעה מוקדמת: בדקות הקרובות צפויות להתקבל התרעות באזורך.`,
			overrideCategory: "rockets",
			wantErr:          false, // Should NOT be expired by 300s rule
			expectedCategory: "rockets",
			expectedCities:   []string{},
		},
		{
			name:             "Early Alert - Not Expired (just under 300s)",
			now:              time.Date(2024, 10, 10, 12, 4, 59, 0, jerusalem), // PubDate 12:00, 299s diff
			text:             `(10/10/2024) 12:00 התרעה מוקדמת: בדקות הקרובות צפויות להתקבל התרעות באזורך.`,
			overrideCategory: "rockets",
			wantErr:          false,
			expectedCategory: "rockets",
			expectedCities:   []string{},
		},
		{
			name:             "Early Alert - Expired (just over 300s)",
			now:              time.Date(2024, 10, 10, 12, 5, 1, 0, jerusalem), // PubDate 12:00, 301s diff
			text:             `(10/10/2024) 12:00 התרעה מוקדמת: בדקות הקרובות צפויות להתקבל התרעות באזורך.`,
			overrideCategory: "rockets",
			wantErr:          true, // Should be expired by 300s rule
		},
		// --- General cases ---
		{
			name: "UAV alert - Valid (Regular 90s rule, under 90s)",
			now:  time.Date(2024, 10, 10, 13, 0, 30, 0, jerusalem), // PubDate 13:00, 30s diff
			text: `🚨 חדירת כלי טיס עוין (10/10/2024) 13:00

אזור הצפון
קריית שמונה (מיידי)

היכנסו למרחב המוגן ושהו בו למשך 10 דקות.`,
			overrideCategory: "", // This is a regular alert
			wantErr:          false,
			expectedCategory: "uav",
			expectedCities:   []string{"קריית שמונה"},
		},
		{
			name: "UAV alert - Expired (Regular 90s rule, over 90s)",
			now:  time.Date(2024, 10, 10, 13, 1, 31, 0, jerusalem), // PubDate 13:00, 91s diff
			text: `🚨 חדירת כלי טיס עוין (10/10/2024) 13:00

אזור הצפון
קריית שמונה (מיידי)

היכנסו למרחב המוגן ושהו בו למשך 10 דקות.`,
			overrideCategory: "",   // This is a regular alert
			wantErr:          true, // Should be expired
		},
		{
			name: "Alert with no cities (Regular, not expired)",
			now:  time.Date(2024, 10, 10, 14, 0, 30, 0, jerusalem), // PubDate 14:00, 30s diff
			text: `🚨 ירי רקטות וטילים (10/10/2024) 14:00

התרעה כללית באזור לא מוגדר.

היכנסו למרחב המוגן ושהו בו למשך 10 דקות.`,
			overrideCategory: "",
			wantErr:          false,
			expectedCategory: "rockets",
			expectedCities:   []string{},
		},
		{
			name: "Regular Alert - Previously 'not expired by 300s rule' (120s diff), now EXPIRED by 90s rule",
			now:  time.Date(2025, 5, 29, 21, 25, 0, 0, jerusalem), // PubDate 21:23, 120s diff
			text: `🚨 ירי רקטות וטילים (29/5/2025) 21:23

אזור שומרון
דולב, טלמון, נריה (דקה וחצי)

היכנסו למרחב המוגן ושהו בו למשך 10 דקות.
להנחיות המלאות - https://www.oref.org.il/heb/life-saving-guidelines/rocket-and-missile-attacks`,
			overrideCategory: "",
			wantErr:          true, // Now expired by 90s rule
		},
	}
}

func Test_processMessage(t *testing.T) {
	districts := district.GetDistricts()
	mockBot := &MockBot{
		SubmittedMessages: make([]*bot.Message, 0),
		Client:            &model.Client4{},
		// Channels:          []*model.Channel{}, // Initialize if needed
	}
	mockBot.Bot.Register()
	go mockBot.Bot.AwaitMessage()
	s := &SourceTelegram{
		Bot: &mockBot.Bot,
	}
	s.Register()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockBot.SubmittedMessages = make([]*bot.Message, 0)
			err := processMessage(tt.text, districts, tt.now, &mockBot.Bot, tt.overrideCategory)

			if tt.wantErr {
				assert.Error(t, err, "Test: %s. Expected error, got nil", tt.name)
			} else {
				assert.NoError(t, err, "Test: %s. Expected no error, got %v", tt.name, err)
			}

			if !tt.wantErr && tt.expectedCategory != "" {
				if len(tt.expectedCities) > 0 {
					if assert.NotEmpty(t, mockBot.SubmittedMessages, "Test: %s. Expected messages, but none were submitted.", tt.name) {
						submittedMsg := mockBot.SubmittedMessages[0]
						assert.Equal(t, tt.expectedCategory, submittedMsg.Category, "Test: %s. Category mismatch.", tt.name)
					}
				} else { // len(tt.expectedCities) == 0
					assert.Empty(t, mockBot.SubmittedMessages, "Test: %s. Expected no messages, but some were submitted.", tt.name)
				}
			}
		})
	}
}

// TestParseMessage_EarlyAlert tests that ParseMessage correctly identifies an early alert
// and calls processMessage with the "rockets" category.
func TestParseMessage_EarlyAlert(t *testing.T) {
	mockBot := &MockBot{
		SubmittedMessages: make([]*bot.Message, 0),
		Client:            &model.Client4{},
	}
	source := &SourceTelegram{
		Bot: &mockBot.Bot,
	}

	alertTime := time.Now().In(jerusalem).Add(-15 * time.Second) // Recent to avoid expiration
	alertDateStr := alertTime.Format("02/01/2006")               // DD/MM/YYYY
	alertTimeStr := alertTime.Format("15:04")                    // HH:MM
	earlyAlertText := fmt.Sprintf("(%s) %s התרעה מוקדמת: בדקות הקרובות צפויות להתקבל התרעות באזורך.", alertDateStr, alertTimeStr)

	update := &tg.UpdateNewChannelMessage{
		Message: &tg.Message{
			Out:     false,
			PeerID:  &tg.PeerChannel{ChannelID: 1441886157}, // pikudhaoref_all
			Message: earlyAlertText,
			Date:    int(time.Now().Unix()),
		},
	}

	err := source.ParseMessage(context.Background(), tg.Entities{}, update)
	assert.NoError(t, err, "ParseMessage failed for early alert.")
	assert.Empty(t, mockBot.SubmittedMessages, "Expected no messages submitted for early alert text with no cities.")
}

func TestParseMessage_Channel2335255539_KeywordFound(t *testing.T) {
	var capturedPostByHook *model.Post
	hookCalled := false
	CreatePostTestHook = func(postToCreate *model.Post) bool {
		capturedPostByHook = postToCreate
		hookCalled = true
		return true
	}
	defer func() { CreatePostTestHook = nil }()

	telegramChannelID := int64(2335255539)
	expectedMattermostChannelID := "mock_mattermost_channel_id_123"
	expectedMattermostChannelName := fmt.Sprintf("telegram-%d", telegramChannelID)

	testBot := &MockBot{ // Use MockBot
		Client: &model.Client4{},
		Channels: []*model.Channel{
			{Id: expectedMattermostChannelID, Name: expectedMattermostChannelName, Type: model.ChannelTypeOpen},
			{Id: "other_channel_id", Name: "some-other-channel", Type: model.ChannelTypeOpen},
		},
	}
	source := &SourceTelegram{
		Bot: &testBot.Bot, // Pass the embedded *bot.Bot
	}

	keyword := "ירוט"
	messageText := fmt.Sprintf("This message contains a %s keyword.", keyword)
	expectedPrefixedMessage := "חדשות ישראל בטלגרם: " + messageText
	updateMessage := &tg.Message{
		Out:     false,
		PeerID:  &tg.PeerChannel{ChannelID: telegramChannelID},
		Message: messageText,
		Date:    int(time.Now().Unix()),
	}
	update := &tg.UpdateNewChannelMessage{Message: updateMessage}

	err := source.ParseMessage(context.Background(), tg.Entities{}, update)
	assert.NoError(t, err)
	assert.True(t, hookCalled, "CreatePostTestHook was not called.")
	if capturedPostByHook != nil { // Check to prevent nil dereference if hookCalled is false
		assert.Equal(t, expectedPrefixedMessage, capturedPostByHook.Message)
		assert.Equal(t, expectedMattermostChannelID, capturedPostByHook.ChannelId)
	} else if hookCalled {
		t.Fatal("Hook was called but capturedPostByHook is nil")
	}
}

func TestParseMessage_Channel2335255539_ChannelNotFound(t *testing.T) {
	hookCalled := false
	CreatePostTestHook = func(postToCreate *model.Post) bool {
		hookCalled = true
		return true
	}
	defer func() { CreatePostTestHook = nil }()

	telegramChannelID := int64(2335255539)
	testBot := &MockBot{ // Use MockBot
		Client:   &model.Client4{},
		Channels: []*model.Channel{{Id: "some_other_id", Name: "another-channel-name", Type: model.ChannelTypeOpen}},
	}
	source := &SourceTelegram{
		Bot: &testBot.Bot, // Pass the embedded *bot.Bot
	}

	keyword := "אזעק"
	messageText := fmt.Sprintf("Alert: %s in the area!", keyword)
	updateMessage := &tg.Message{
		PeerID:  &tg.PeerChannel{ChannelID: telegramChannelID},
		Message: messageText,
		Date:    int(time.Now().Unix()),
	}
	update := &tg.UpdateNewChannelMessage{Message: updateMessage}

	err := source.ParseMessage(context.Background(), tg.Entities{}, update)
	assert.NoError(t, err)
	assert.False(t, hookCalled, "CreatePostTestHook was called, but should not have been.")
}

func TestParseMessage_Channel2335255539_KeywordNotFound(t *testing.T) {
	hookCalled := false
	CreatePostTestHook = func(postToCreate *model.Post) bool {
		hookCalled = true
		return true
	}
	defer func() { CreatePostTestHook = nil }()

	telegramChannelID := int64(2335255539)
	expectedMattermostChannelID := "mock_mattermost_channel_id_123"
	expectedMattermostChannelName := fmt.Sprintf("telegram-%d", telegramChannelID)
	testBot := &MockBot{ // Use MockBot
		Client:   &model.Client4{},
		Channels: []*model.Channel{{Id: expectedMattermostChannelID, Name: expectedMattermostChannelName, Type: model.ChannelTypeOpen}},
	}
	source := &SourceTelegram{
		Bot: &testBot.Bot, // Pass the embedded *bot.Bot
	}

	messageText := "This is a regular message with no special keywords."
	updateMessage := &tg.Message{
		PeerID:  &tg.PeerChannel{ChannelID: telegramChannelID},
		Message: messageText,
		Date:    int(time.Now().Unix()),
	}
	update := &tg.UpdateNewChannelMessage{Message: updateMessage}

	err := source.ParseMessage(context.Background(), tg.Entities{}, update)
	assert.NoError(t, err)
	assert.False(t, hookCalled, "CreatePostTestHook was called, but should not have been.")

}

// TestBotWithInterceptor wraps a Bot to intercept SubmitMessage calls
type TestBotWithInterceptor struct {
	*bot.Bot
	SubmittedMessages []*bot.Message
}

func (t *TestBotWithInterceptor) SubmitMessage(msg *bot.Message) {
	t.SubmittedMessages = append(t.SubmittedMessages, msg)
}

// TestProcessEarlyAlertMessage tests processing of early alert messages with multiple areas and cities
func TestProcessEarlyAlertMessage(t *testing.T) {
	districts := district.GetDistricts()
	mockBot := &MockBot{
		SubmittedMessages: make([]*bot.Message, 0),
		Client:            &model.Client4{},
	}
	mockBot.Bot.Register()
	
	// Create an interceptor bot for testing
	testBot := &TestBotWithInterceptor{
		Bot:               &mockBot.Bot,
		SubmittedMessages: make([]*bot.Message, 0),
	}
	
	// Test with the actual early alert message format
	now := time.Date(2025, 1, 6, 16, 48, 0, 0, jerusalem)
	text := `🚨 עדכון (6/1/2025) 16:47

בדקות הקרובות צפויות להתקבל התרעות באזורך
עליך לשפר את מיקומך למיגון המיטבי בקרבתך. במקרה של קבלת התרעה, יש להיכנס למרחב המוגן ולשהות בו 10 דקות.

אזור דן
אור יהודה, אזור, בית עלמין מורשה, בני ברק, בת ים, גבעת השלושה, גבעת שמואל, גבעתיים, גני תקווה, גת רימון, חולון, יהוד מונוסון, כפר סירקין, מגשימים, מעש, מקווה ישראל, סביון, פתח תקווה, קריית אונו, רמת גן - מזרח, רמת גן - מערב, תל אביב - דרום העיר ויפו, תל אביב - מזרח, תל אביב - מרכז העיר, תל אביב - עבר הירקון

אזור השפלה
אזור תעשייה נשר - רמלה, אזור תעשייה רגמ, אחיסמך, אחיעזר, אירוס, באר יעקב, בית דגן, בית חנן, בית חשמונאי, בית עובד, בית עוזיאל, בן שמן, גאליה, גזר, גיבתון, גינתון, גן שורק, גן שלמה, גנות, גני הדר, גני יוחנן, זיתן, חולדה, חמד, חניון הנתיב מהיר, יגל, יד רמב''ם, יסודות, יציץ, ישרש, כפר ביל''ו, כפר בן נון, כפר חב''ד, כפר נוער בן שמן, כפר שמואל, כרמי יוסף, לוד, מזכרת בתיה, מצליח, משמר איילון, משמר דוד, משמר השבעה, נטעים, ניר צבי, נס ציונה, נען, נצר חזני, נצר סרני, סתריה, עזריה, עיינות, פארק תעשיות פלמחים, פדיה, פתחיה, צפריה, קריית עקרון, ראשון לציון - מזרח, ראשון לציון - מערב, רחובות, רמות מאיר, רמלה, תעשיון צריפין

אזור יהודה
אבו נוור, אדורה, אדוריים, אזור תעשייה מיתרים, אלון שבות, אליאב, אלעזר, אמציה, אפרת, בית חג"י, בית יתיר, ביתר עילית, בני דקלים, בת עין, גבעות, היישוב היהודי חברון, הר גילה, הר עמשא, טנא עומרים, כפר אלדד, כפר עציון, כרמי צור, כרמי קטיף, כרמל, מגדל עוז, מיצד, מעון, מעלה אדומים, מעלה חבר, מעלה עמוס, מעלה רחבעם, נגוהות, נווה דניאל, נוקדים, נטע, סוסיא, עשהאל, עתניאל, פארק תעשיות מגדל עוז, פני קדם, צומת הגוש, קידר, קריית ארבע, ראש צורים, שדה בר, שומריה, שמעה, שני ליבנה, שקף, תלם, תקוע

אזור ירושלים
אבן ספיר, אורה, בית זית, גבעון החדשה, גבעת זאב, ירושלים - אזור תעשייה עטרות, ירושלים - דרום, ירושלים - כפר עקב, ירושלים - מזרח, ירושלים - מערב, ירושלים - מרכז, ירושלים - צפון, מבשרת ציון, מוצא עילית, נבי סמואל, עמינדב, פנימיית עין כרם`
	
	err := processEarlyAlertMessageWithBot(text, districts, now, testBot)
	assert.NoError(t, err, "Expected no error processing early alert")
	
	// Check that messages were submitted
	assert.NotEmpty(t, testBot.SubmittedMessages, "Expected messages to be submitted")
	
	// Check that all messages have the correct category
	for _, msg := range testBot.SubmittedMessages {
		assert.Equal(t, "rockets", msg.Category, "All early alert messages should have 'rockets' category")
	}
	
	// Test with expired early alert (older than 5 minutes)
	testBot.SubmittedMessages = make([]*bot.Message, 0)
	oldNow := time.Date(2025, 1, 6, 16, 53, 0, 0, jerusalem) // 6 minutes after the alert
	err = processEarlyAlertMessageWithBot(text, districts, oldNow, testBot)
	assert.Error(t, err, "Expected error for expired early alert")
	assert.Empty(t, testBot.SubmittedMessages, "No messages should be submitted for expired alert")
}

// processEarlyAlertMessageWithBot is a test helper that accepts an interface
func processEarlyAlertMessageWithBot(text string, districts district.Districts, now time.Time, b interface{ SubmitMessage(*bot.Message) }) error {
	pubDate := extractPubTime(text)
	
	// Check if message is expired (early alerts expire after 5 minutes)
	err := checkExpired(pubDate, text, now, true)
	if err != nil {
		return err
	}
	
	dedup := make(map[string]*bot.Message)
	var dedupOrder []string
	
	// Extract all area sections from the early alert
	areaMatches := extractEarlyAlertAreasRe.FindAllStringSubmatch(text, -1)
	
	var allCities []string
	for _, match := range areaMatches {
		if len(match) >= 3 {
			// match[1] is the area name (e.g., "דן")
			// match[2] is the comma-separated list of cities
			citiesStr := match[2]
			
			// Split cities by comma and process each one
			cities := strings.Split(citiesStr, ",")
			for _, city := range cities {
				city = strings.TrimSpace(city)
				if city != "" {
					allCities = append(allCities, city)
				}
			}
		}
	}
	
	// Group cities by district to create one message per district
	districtToCities := make(map[district.ID][]string)
	for _, city := range allCities {
		districtID := district.GetDistrictByCity(city)
		if districtID == "" {
			// City not found in district database, log and skip
			mlog.Debug("City not found in district database", mlog.String("city", city))
			continue
		}
		districtToCities[districtID] = append(districtToCities[districtID], city)
	}
	
	// Create messages for each district
	for districtID := range districtToCities {
		cityObj := districts["he"][districtID]
		msg := bot.NewMessage("instructions", "rockets", cityObj.SafetyBufferSeconds, pubDate)
		msg.AppendDistrict(districtID)
		hash := msg.GetHash()
		if _, ok := dedup[hash]; !ok {
			dedup[hash] = &msg
			dedupOrder = append(dedupOrder, hash)
		}
	}
	
	mlog.Info("Early alert message processed", 
		mlog.String("pubDate", pubDate),
		mlog.Int("areas_found", len(areaMatches)),
		mlog.Int("cities_found", len(allCities)),
		mlog.Int("unique_districts", len(dedup)))
	
	for _, hash := range dedupOrder {
		b.SubmitMessage(dedup[hash])
	}
	
	return nil
}
