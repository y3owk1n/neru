//
//  accessibility_element.m
//  Neru
//
//  Copyright © 2025 Neru. All rights reserved.
//

#import "accessibility.h"
#import "accessibility_visibility.h"

#import <Cocoa/Cocoa.h>
#include <pthread.h>

#pragma mark - Element Accessor Functions

/// Get focused application
/// @return Focused application reference
void *NeruGetFocusedApplication(void) {
	@autoreleasepool {
		AXUIElementRef systemWide = AXUIElementCreateSystemWide();
		if (systemWide) {
			AXUIElementRef focusedApp = NULL;
			AXError error =
			    AXUIElementCopyAttributeValue(systemWide, kAXFocusedApplicationAttribute, (CFTypeRef *)&focusedApp);

			CFRelease(systemWide);

			if (error == kAXErrorSuccess && focusedApp) {
				return (void *)focusedApp;
			}
		}

		// Fallback: use NSWorkspace frontmostApplication
		NSRunningApplication *front = [NSWorkspace sharedWorkspace].frontmostApplication;
		if (!front)
			return NULL;

		pid_t pid = front.processIdentifier;
		AXUIElementRef axApp = AXUIElementCreateApplication(pid);
		return (void *)axApp;
	}
}

/// Get the menu bar element of an application
/// @param app Application reference
/// @return Menu bar element reference
void *NeruGetMenuBar(void *app) {
	if (!app)
		return NULL;

	AXUIElementRef axApp = (AXUIElementRef)app;
	AXUIElementRef menubar = NULL;
	AXError error = AXUIElementCopyAttributeValue(axApp, kAXMenuBarAttribute, (CFTypeRef *)&menubar);

	if (error != kAXErrorSuccess) {
		return NULL;
	}

	return (void *)menubar;
}

/// Get application by PID
/// @param pid Process identifier
/// @return Application reference
void *NeruGetApplicationByPID(int pid) {
	AXUIElementRef app = AXUIElementCreateApplication(pid);
	return (void *)app;
}

/// Get application by bundle identifier
/// @param bundle_id Bundle identifier
/// @return Application reference
void *NeruGetApplicationByBundleId(const char *bundle_id) {
	if (!bundle_id)
		return NULL;

	@autoreleasepool {
		NSString *bundleIdStr = [NSString stringWithUTF8String:bundle_id];
		if (!bundleIdStr) {
			return NULL;
		}
		NSArray<NSRunningApplication *> *apps =
		    [NSRunningApplication runningApplicationsWithBundleIdentifier:bundleIdStr];

		if (apps.count == 0) {
			return NULL;
		}

		NSRunningApplication *app = apps.firstObject;
		pid_t pid = app.processIdentifier;
		AXUIElementRef axApp = AXUIElementCreateApplication(pid);
		return (void *)axApp;
	}
}

/// Detect an app bundle's engine from its files and Info.plist keys, with no
/// hardcoded app names. Checks in order:
///   1. Electron Framework.framework                      -> electron
///   2. app_mode_loader in a framework's Helpers/         -> chromium
///   3. CrAppModeShortcutIDKey (Chrome PWA app shim)      -> chromium
///   4. XUL engine + Contents/Resources/browser/          -> firefox
///   5. LSTemplateApplication=1 (Safari PWA)              -> webkit
///   6. http/https URL scheme registration                -> webkit
///
/// @param bundle_id Bundle identifier
/// @return "electron", "chromium", "firefox", "webkit", or NULL if unknown
char *NeruDetectBundleType(const char *bundle_id) {
	if (!bundle_id)
		return NULL;

	@autoreleasepool {
		NSString *bundleIdStr = [NSString stringWithUTF8String:bundle_id];
		if (!bundleIdStr) {
			return NULL;
		}

		// Prefer the running app's bundle. LaunchServices can list several
		// bundles per ID in no stable order (Discord's Squirrel stub has no
		// Electron framework). Fall back to LaunchServices when not running.
		NSURL *bundleURL = nil;
		NSArray *running = [NSRunningApplication runningApplicationsWithBundleIdentifier:bundleIdStr];
		if (running.count > 0) {
			bundleURL = [running.firstObject bundleURL];
		}

		if (!bundleURL) {
			CFArrayRef appURLs = LSCopyApplicationURLsForBundleIdentifier((__bridge CFStringRef)bundleIdStr, NULL);
			if (appURLs) {
				CFIndex count = CFArrayGetCount(appURLs);
				if (count > 0) {
					bundleURL = (__bridge NSURL *)CFArrayGetValueAtIndex(appURLs, 0);
				}
				CFRelease(appURLs);
			}
		}

		if (!bundleURL)
			return NULL;

		NSString *bundlePath = [bundleURL path];
		NSFileManager *fm = [NSFileManager defaultManager];

		// 1. Electron Framework.framework is the definitive Electron marker
		NSString *frameworksPath = [bundlePath stringByAppendingPathComponent:@"Contents/Frameworks"];
		if ([fm fileExistsAtPath:[frameworksPath stringByAppendingPathComponent:@"Electron Framework.framework"]])
			return strdup("electron");

		// 2. app_mode_loader in a framework's Helpers/ marks a Chromium browser.
		//    Electron/CEF/Qt runtimes lack it. Some browsers (ChatGPT Atlas) nest
		//    the real one under Contents/Support/<App>.app, so scan those too.
		NSString *supportPath = [bundlePath stringByAppendingPathComponent:@"Contents/Support"];
		NSMutableArray *frameworksDirs = [NSMutableArray arrayWithObject:frameworksPath];
		for (NSString *sub in [fm contentsOfDirectoryAtPath:supportPath error:nil]) {
			if ([sub hasSuffix:@".app"])
				[frameworksDirs addObject:[[supportPath stringByAppendingPathComponent:sub]
				                              stringByAppendingPathComponent:@"Contents/Frameworks"]];
		}
		for (NSString *frameworksDir in frameworksDirs) {
			NSArray *fwItems = [fm contentsOfDirectoryAtPath:frameworksDir error:nil];
			for (NSString *item in fwItems) {
				if (![item hasSuffix:@".framework"])
					continue;
				NSString *fwPath = [frameworksDir stringByAppendingPathComponent:item];
				NSString *loaderPath = [fwPath stringByAppendingPathComponent:@"Helpers/app_mode_loader"];
				if ([fm fileExistsAtPath:loaderPath])
					return strdup("chromium");
			}
		}

		// 3. Any CrAppMode* key marks a Chrome PWA shim, which loads Chromium
		//    from the parent browser.
		NSString *plistPath = [bundlePath stringByAppendingPathComponent:@"Contents/Info.plist"];
		NSDictionary *info = [NSDictionary dictionaryWithContentsOfFile:plistPath];
		if (info) {
			for (NSString *key in info) {
				if ([key hasPrefix:@"CrAppMode"]) {
					return strdup("chromium");
				}
			}
		}

		// 4. XUL plus Contents/Resources/browser marks a Gecko browser. The
		//    browser dir excludes Thunderbird and SeaMonkey, which ship XUL too.
		NSString *xulPath = [bundlePath stringByAppendingPathComponent:@"Contents/MacOS/XUL"];
		NSString *browserPath = [bundlePath stringByAppendingPathComponent:@"Contents/Resources/browser"];
		BOOL browserIsDir = NO;
		BOOL hasBrowserDir = [fm fileExistsAtPath:browserPath isDirectory:&browserIsDir] && browserIsDir;
		if ([fm fileExistsAtPath:xulPath] && hasBrowserDir)
			return strdup("firefox");

		// 5. LSTemplateApplication marks Safari web apps (Add to Dock). They
		//    register "x-webkit-app-launch" and no http scheme.
		if ([info[@"LSTemplateApplication"] boolValue])
			return strdup("webkit");

		// 6. Only browsers register http/https URL schemes.
		NSArray *urlTypes = info[@"CFBundleURLTypes"];
		if (urlTypes) {
			for (NSDictionary *urlType in urlTypes) {
				NSArray *schemes = urlType[@"CFBundleURLSchemes"];
				if (!schemes)
					continue;
				for (NSString *scheme in schemes) {
					if ([[scheme lowercaseString] isEqualToString:@"http"] ||
					    [[scheme lowercaseString] isEqualToString:@"https"]) {
						return strdup("webkit");
					}
				}
			}
		}

		return NULL;
	}
}

#pragma mark - Element Information Functions

/// Copy attributes one call each, shaped like
/// AXUIElementCopyMultipleAttributeValues output with kCFNull for unread
/// slots. Once the element dies or times out, the remaining slots are kCFNull.
/// @param element Element reference, borrowed
/// @param attributes Attribute names
/// @return The values, owned by the caller, or NULL if the array could not be made
static CFArrayRef copyAttributeValuesOneByOne(AXUIElementRef element, CFArrayRef attributes) {
	CFIndex count = CFArrayGetCount(attributes);
	CFMutableArrayRef values = CFArrayCreateMutable(NULL, count, &kCFTypeArrayCallBacks);
	if (!values)
		return NULL;

	bool unreachable = false;

	for (CFIndex i = 0; i < count; i++) {
		CFTypeRef value = NULL;

		if (!unreachable) {
			CFStringRef attribute = (CFStringRef)CFArrayGetValueAtIndex(attributes, i);
			AXError error = AXUIElementCopyAttributeValue(element, attribute, &value);
			unreachable = error == kAXErrorInvalidUIElement || error == kAXErrorCannotComplete;
		}

		if (value) {
			CFArrayAppendValue(values, value);
			CFRelease(value);
		} else {
			CFArrayAppendValue(values, kCFNull);
		}
	}

	return values;
}

/// Get element information using batched attribute queries
/// @param element Element reference
/// @return Element information structure
ElementInfo *NeruGetElementInfo(void *element) {
	if (!element)
		return NULL;

	@autoreleasepool {
		AXUIElementRef axElement = (AXUIElementRef)element;
		ElementInfo *info = (ElementInfo *)calloc(1, sizeof(ElementInfo));
		if (!info)
			return NULL;

		info->isVisible = true;  // default visible when attribute not available

		static CFStringRef kVisibleAttr = CFSTR("AXVisible");
		const CFIndex attributeCount = 13;

		CFArrayRef attributes = CFArrayCreate(
		    NULL,
		    (const void **)(CFTypeRef[]){
		        kAXPositionAttribute,
		        kAXSizeAttribute,
		        kAXTitleAttribute,
		        kAXDescriptionAttribute,
		        kAXValueAttribute,
		        kAXIdentifierAttribute,
		        kAXRoleAttribute,
		        kAXSubroleAttribute,
		        kAXRoleDescriptionAttribute,
		        kAXEnabledAttribute,
		        kAXFocusedAttribute,
		        kAXHiddenAttribute,
		        kVisibleAttr,
		    },
		    attributeCount, &kCFTypeArrayCallBacks);

		if (!attributes) {
			free(info);
			return NULL;
		}

		CFArrayRef values = NULL;
		AXError error = AXUIElementCopyMultipleAttributeValues(axElement, attributes, 0, &values);

		// One rejected attribute fails the whole batch (Stage Manager strip
		// buttons answer AXIdentifier with kAXErrorIllegalArgument). Fall back
		// to one read per attribute. Other errors would just repeat, so skip.
		if (error == kAXErrorIllegalArgument) {
			if (values)
				CFRelease(values);
			values = copyAttributeValuesOneByOne(axElement, attributes);
			error = values ? kAXErrorSuccess : error;
		}
		CFRelease(attributes);

		// The target app builds this reply and it can be short. Reading past
		// the end throws and aborts the daemon, so treat it as unreadable.
		if (error != kAXErrorSuccess || !values || CFArrayGetCount(values) < attributeCount) {
			if (values)
				CFRelease(values);
			pid_t pid;
			if (AXUIElementGetPid(axElement, &pid) == kAXErrorSuccess) {
				info->pid = pid;
			}
			return info;
		}

		// One slot per attribute from here. Failed slots hold an AX error
		// placeholder or kCFNull, which the type checks below reject.
		CFTypeRef positionValue = (CFTypeRef)CFArrayGetValueAtIndex(values, 0);
		if (positionValue && CFGetTypeID(positionValue) == AXValueGetTypeID()) {
			CGPoint point;
			if (AXValueGetValue((AXValueRef)positionValue, kAXValueCGPointType, &point)) {
				info->position = point;
			}
		}

		CFTypeRef sizeValue = (CFTypeRef)CFArrayGetValueAtIndex(values, 1);
		if (sizeValue && CFGetTypeID(sizeValue) == AXValueGetTypeID()) {
			CGSize size;
			if (AXValueGetValue((AXValueRef)sizeValue, kAXValueCGSizeType, &size)) {
				info->size = size;
			}
		}

		CFTypeRef titleValue = (CFTypeRef)CFArrayGetValueAtIndex(values, 2);
		if (titleValue && CFGetTypeID(titleValue) == CFStringGetTypeID()) {
			info->title = NeruCFStringToCString((CFStringRef)titleValue);
		}

		CFTypeRef descValue = (CFTypeRef)CFArrayGetValueAtIndex(values, 3);
		if (descValue && CFGetTypeID(descValue) == CFStringGetTypeID()) {
			info->description = NeruCFStringToCString((CFStringRef)descValue);
		}

		CFTypeRef valueValue = (CFTypeRef)CFArrayGetValueAtIndex(values, 4);
		if (valueValue && CFGetTypeID(valueValue) == CFStringGetTypeID()) {
			info->value = NeruCFStringToCString((CFStringRef)valueValue);
		}

		CFTypeRef identifierValue = (CFTypeRef)CFArrayGetValueAtIndex(values, 5);
		if (identifierValue && CFGetTypeID(identifierValue) == CFStringGetTypeID()) {
			info->identifier = NeruCFStringToCString((CFStringRef)identifierValue);
		}

		CFTypeRef roleValue = (CFTypeRef)CFArrayGetValueAtIndex(values, 6);
		if (roleValue && CFGetTypeID(roleValue) == CFStringGetTypeID()) {
			info->role = NeruCFStringToCString((CFStringRef)roleValue);
		}

		CFTypeRef subroleValue = (CFTypeRef)CFArrayGetValueAtIndex(values, 7);
		if (subroleValue && CFGetTypeID(subroleValue) == CFStringGetTypeID()) {
			info->subrole = NeruCFStringToCString((CFStringRef)subroleValue);
		}

		CFTypeRef roleDescValue = (CFTypeRef)CFArrayGetValueAtIndex(values, 8);
		if (roleDescValue && CFGetTypeID(roleDescValue) == CFStringGetTypeID()) {
			info->roleDescription = NeruCFStringToCString((CFStringRef)roleDescValue);
		}

		CFTypeRef enabledValue = (CFTypeRef)CFArrayGetValueAtIndex(values, 9);
		if (enabledValue && CFGetTypeID(enabledValue) == CFBooleanGetTypeID()) {
			info->isEnabled = CFBooleanGetValue((CFBooleanRef)enabledValue);
			info->hasEnabledAttribute = true;
		}

		CFTypeRef focusedValue = (CFTypeRef)CFArrayGetValueAtIndex(values, 10);
		if (focusedValue && CFGetTypeID(focusedValue) == CFBooleanGetTypeID()) {
			info->isFocused = CFBooleanGetValue((CFBooleanRef)focusedValue);
		}

		CFTypeRef hiddenValue = (CFTypeRef)CFArrayGetValueAtIndex(values, 11);
		if (hiddenValue && CFGetTypeID(hiddenValue) == CFBooleanGetTypeID()) {
			info->isHidden = CFBooleanGetValue((CFBooleanRef)hiddenValue);
		}

		CFTypeRef visibleValue = (CFTypeRef)CFArrayGetValueAtIndex(values, 12);
		if (visibleValue && CFGetTypeID(visibleValue) == CFBooleanGetTypeID()) {
			info->isVisible = CFBooleanGetValue((CFBooleanRef)visibleValue);
		}

		CFRelease(values);

		pid_t pid;
		if (AXUIElementGetPid(axElement, &pid) == kAXErrorSuccess) {
			info->pid = pid;
		}

		return info;
	}
}

/// Free element info
/// @param info Element information structure
void NeruFreeElementInfo(ElementInfo *info) {
	if (!info)
		return;

	if (info->title)
		free(info->title);
	if (info->description)
		free(info->description);
	if (info->value)
		free(info->value);
	if (info->identifier)
		free(info->identifier);
	if (info->role)
		free(info->role);
	if (info->subrole)
		free(info->subrole);
	if (info->roleDescription)
		free(info->roleDescription);

	free(info);
}

#pragma mark - Cached System-Wide Element

static AXUIElementRef cachedSystemWideElement = NULL;
static pthread_mutex_t systemWideMutex = PTHREAD_MUTEX_INITIALIZER;

static AXUIElementRef getCachedSystemWideElement(void) {
	pthread_mutex_lock(&systemWideMutex);
	if (!cachedSystemWideElement) {
		cachedSystemWideElement = AXUIElementCreateSystemWide();
	}
	if (cachedSystemWideElement) {
		CFRetain(cachedSystemWideElement);
	}
	pthread_mutex_unlock(&systemWideMutex);
	return cachedSystemWideElement;
}

#pragma mark - Position Functions

/// Get the center point of an element
/// @param element Element reference
/// @param outPoint Output parameter for center point
/// @return 1 on success, 0 on failure
int NeruGetElementCenter(void *element, CGPoint *outPoint) {
	if (!element || !outPoint)
		return 0;

	AXUIElementRef axElement = (AXUIElementRef)element;
	*outPoint = CGPointZero;

	CFArrayRef attributes = CFArrayCreate(
	    NULL,
	    (const void **)(CFTypeRef[]){
	        kAXPositionAttribute,
	        kAXSizeAttribute,
	    },
	    2, &kCFTypeArrayCallBacks);

	if (!attributes)
		return 0;

	CFArrayRef values = NULL;
	AXError error = AXUIElementCopyMultipleAttributeValues(axElement, attributes, 0, &values);
	CFRelease(attributes);

	if (error != kAXErrorSuccess || !values) {
		if (values)
			CFRelease(values);
		return 0;
	}

	CFIndex count = CFArrayGetCount(values);

	if (count < 1) {
		CFRelease(values);
		return 0;
	}

	CFTypeRef positionRef = (CFTypeRef)CFArrayGetValueAtIndex(values, 0);
	if (!positionRef || CFGetTypeID(positionRef) != AXValueGetTypeID()) {
		CFRelease(values);
		return 0;
	}

	if (!AXValueGetValue((AXValueRef)positionRef, kAXValueCGPointType, outPoint)) {
		CFRelease(values);
		return 0;
	}

	if (count > 1) {
		CFTypeRef sizeRef = (CFTypeRef)CFArrayGetValueAtIndex(values, 1);
		if (sizeRef && CFGetTypeID(sizeRef) == AXValueGetTypeID()) {
			CGSize size;
			if (AXValueGetValue((AXValueRef)sizeRef, kAXValueCGSizeType, &size)) {
				outPoint->x += size.width / 2.0;
				outPoint->y += size.height / 2.0;
			}
		}
	}

	CFRelease(values);
	return 1;
}

#pragma mark - Child Element Functions

/// Copy an attribute whose value is an array of elements, each retained for
/// the caller.
/// @param element Element reference
/// @param attribute Attribute name
/// @param count Output parameter for number of elements
/// @return Array of element references, or NULL when the attribute is missing
static void **copyElementArray(void *element, CFStringRef attribute, int *count) {
	if (!element || !count)
		return NULL;

	*count = 0;

	CFTypeRef value = NULL;
	if (AXUIElementCopyAttributeValue((AXUIElementRef)element, attribute, &value) != kAXErrorSuccess)
		return NULL;

	if (CFGetTypeID(value) != CFArrayGetTypeID()) {
		CFRelease(value);
		return NULL;
	}

	CFArrayRef elements = (CFArrayRef)value;
	CFIndex elementCount = CFArrayGetCount(elements);

	void **result = (void **)malloc(elementCount * sizeof(void *));
	if (!result) {
		CFRelease(value);
		return NULL;
	}

	for (CFIndex i = 0; i < elementCount; i++) {
		AXUIElementRef child = (AXUIElementRef)CFArrayGetValueAtIndex(elements, i);
		CFRetain(child);
		result[i] = (void *)child;
	}

	*count = (int)elementCount;
	CFRelease(value);
	return result;
}

/// Get child elements
/// @param element Element reference
/// @param count Output parameter for number of children
/// @return Array of child element references
void **NeruGetChildren(void *element, int *count) { return copyElementArray(element, kAXChildrenAttribute, count); }

/// Get visible rows of an element
/// @param element Element reference
/// @param count Output parameter for number of rows
/// @return Array of row element references
void **NeruGetVisibleRows(void *element, int *count) {
	return copyElementArray(element, kAXVisibleRowsAttribute, count);
}

/// Get the children of an element that are on screen
/// @param element Element reference
/// @param count Output parameter for number of children
/// @return Array of child element references
void **NeruGetVisibleChildren(void *element, int *count) {
	return copyElementArray(element, kAXVisibleChildrenAttribute, count);
}

#pragma mark - Click Action Functions

static bool elementOrAncestorMatches(AXUIElementRef element, AXUIElementRef target) {
	if (!element || !target) {
		return false;
	}

	AXUIElementRef current = element;
	CFRetain(current);

	// Walk at most 16 parents. Deeper walks cost AX calls on obscured elements.
	for (int depth = 0; current && depth < 16; depth++) {
		if (CFEqual(current, target)) {
			CFRelease(current);
			return true;
		}

		AXUIElementRef parent = NULL;
		AXError error = AXUIElementCopyAttributeValue(current, kAXParentAttribute, (CFTypeRef *)&parent);
		CFRelease(current);

		if (error != kAXErrorSuccess || !parent) {
			return false;
		}

		current = parent;
	}

	if (current) {
		CFRelease(current);
	}

	return false;
}

/// Fast visibility check using a pre-computed center point
/// Skips hidden/visible attribute checks (caller handles those) and position fetch.
/// Caller should compute center from ElementInfo (already fetched during tree building).
/// @param element Element reference
/// @param center Pre-computed center point
/// @return 1 if the element itself is the hit-test result at the point, or the result is a descendant of the element, 0
/// otherwise
int NeruIsElementVisibleAtPoint(void *element, CGPoint center) {
	if (!element)
		return 0;

	AXUIElementRef axElement = (AXUIElementRef)element;

	AXUIElementRef systemWide = getCachedSystemWideElement();
	if (!systemWide)
		return 1;

	AXUIElementRef hitElement = NULL;
	AXError error = AXUIElementCopyElementAtPosition(systemWide, center.x, center.y, &hitElement);
	CFRelease(systemWide);

	if (error != kAXErrorSuccess || !hitElement)
		return 0;

	bool visible = elementOrAncestorMatches(hitElement, axElement);
	CFRelease(hitElement);

	return visible ? 1 : 0;
}

/// Get element frame (AXPosition + AXSize) via batch attribute fetch.
static bool getElementFrame(AXUIElementRef element, CGRect *outFrame) {
	if (!element || !outFrame)
		return false;

	CFTypeRef attrs[] = {kAXPositionAttribute, kAXSizeAttribute};
	CFArrayRef attrArray = CFArrayCreate(NULL, (const void **)attrs, 2, &kCFTypeArrayCallBacks);
	if (!attrArray)
		return false;

	CFArrayRef values = NULL;
	AXError err = AXUIElementCopyMultipleAttributeValues(element, attrArray, 0, &values);
	CFRelease(attrArray);

	if (err != kAXErrorSuccess || !values || CFArrayGetCount(values) < 2) {
		if (values)
			CFRelease(values);
		return false;
	}

	CGPoint position = CGPointZero;
	CGSize size = CGSizeZero;

	CFTypeRef posRef = CFArrayGetValueAtIndex(values, 0);
	if (posRef && CFGetTypeID(posRef) == AXValueGetTypeID())
		AXValueGetValue((AXValueRef)posRef, kAXValueCGPointType, &position);

	CFTypeRef sizeRef = CFArrayGetValueAtIndex(values, 1);
	if (sizeRef && CFGetTypeID(sizeRef) == AXValueGetTypeID())
		AXValueGetValue((AXValueRef)sizeRef, kAXValueCGSizeType, &size);

	CFRelease(values);

	outFrame->origin = position;
	outFrame->size = size;
	return true;
}

/// Whether the element lists an action that clicking it would perform.
/// @param element Element reference, borrowed
static bool hasClickActionName(AXUIElementRef element) {
	CFArrayRef actions = NULL;
	if (AXUIElementCopyActionNames(element, &actions) != kAXErrorSuccess || !actions)
		return false;

	bool found = false;
	CFIndex count = CFArrayGetCount(actions);
	for (CFIndex i = 0; i < count && !found; i++) {
		CFStringRef action = (CFStringRef)CFArrayGetValueAtIndex(actions, i);
		if (!action)
			continue;

		found = CFStringCompare(action, kAXPressAction, 0) == kCFCompareEqualTo ||
		        CFStringCompare(action, CFSTR("AXShowMenu"), 0) == kCFCompareEqualTo ||
		        CFStringCompare(action, CFSTR("AXConfirm"), 0) == kCFCompareEqualTo ||
		        CFStringCompare(action, CFSTR("AXPick"), 0) == kCFCompareEqualTo ||
		        CFStringCompare(action, CFSTR("AXRaise"), 0) == kCFCompareEqualTo;
	}

	CFRelease(actions);

	return found;
}

/// Check if element has click action
/// @param element Element reference
/// @param skipVisCheck If true, skip the expensive hit-test visibility check
/// @param preHidden Pre-fetched AXHidden value
/// @param preVisible Pre-fetched AXVisible value
/// @param preEnabled Pre-fetched AXEnabled value
/// @param hasEnabledAttr Whether AXEnabled attribute exists on this element
/// @param preRole Pre-fetched AXRole as C string
/// @param centerX Pre-computed center X (from ElementInfo)
/// @param centerY Pre-computed center Y (from ElementInfo)
/// @return 1 if element is clickable, 0 otherwise
int NeruHasClickAction(
    void *element, bool skipVisCheck, bool preHidden, bool preVisible, bool preEnabled, bool hasEnabledAttr,
    const char *preRole, bool preIsWidget, double centerX, double centerY) {
	if (!element)
		return 0;

	AXUIElementRef axElement = (AXUIElementRef)element;

	if (preHidden || !preVisible)
		return 0;

	// Use pre-computed center from ElementInfo (no redundant AX call).
	CGPoint visCenter = CGPointMake(centerX, centerY);

#define visHit (!skipVisCheck ? NeruIsElementVisibleAtPoint((void *)axElement, visCenter) : 1)

	bool isDisabled = hasEnabledAttr && !preEnabled;
	bool isContainer = preRole && (strcmp(preRole, "AXScrollArea") == 0 || strcmp(preRole, "AXGroup") == 0 ||
	                               strcmp(preRole, "AXSplitGroup") == 0);

	// Enabled non-containers are hinted regardless of actions. For a disabled
	// element a click action rules it out, for a container it rules it in.
	if (!isDisabled && !isContainer)
		return visHit;

	if (hasClickActionName(axElement))
		return isDisabled ? 0 : visHit;

	if (!isContainer)
		return visHit;

	// A container without a click action is hinted only when it is an enabled widget.
	if (!preIsWidget || isDisabled)
		return 0;

	return visHit;

#undef visHit
}

#pragma mark - Attribute Functions

/// Get element attribute value
/// @param element Element reference
/// @param attribute Attribute name
/// @return Attribute value string
char *NeruGetElementAttribute(void *element, const char *attribute) {
	if (!element || !attribute)
		return NULL;

	AXUIElementRef axElement = (AXUIElementRef)element;
	CFStringRef attrName = CFStringCreateWithCString(NULL, attribute, kCFStringEncodingUTF8);
	if (!attrName)
		return NULL;

	CFTypeRef value = NULL;
	AXError error = AXUIElementCopyAttributeValue(axElement, attrName, &value);
	CFRelease(attrName);

	if (error != kAXErrorSuccess || !value) {
		return NULL;
	}

	char *result = NULL;

	if (CFGetTypeID(value) == CFStringGetTypeID()) {
		result = NeruCFStringToCString((CFStringRef)value);
	} else if (CFGetTypeID(value) == AXValueGetTypeID()) {
		AXValueType valueType = AXValueGetType((AXValueRef)value);

		if (valueType == kAXValueCGRectType) {
			CGRect rect;
			if (AXValueGetValue((AXValueRef)value, kAXValueCGRectType, &rect)) {
				result = malloc(128);
				if (result) {
					snprintf(
					    result, 128, "{{%.1f, %.1f}, {%.1f, %.1f}}", rect.origin.x, rect.origin.y, rect.size.width,
					    rect.size.height);
				}
			}
		} else if (valueType == kAXValueCGPointType) {
			CGPoint point;
			if (AXValueGetValue((AXValueRef)value, kAXValueCGPointType, &point)) {
				result = malloc(64);
				if (result) {
					snprintf(result, 64, "{%.1f, %.1f}", point.x, point.y);
				}
			}
		} else if (valueType == kAXValueCGSizeType) {
			CGSize size;
			if (AXValueGetValue((AXValueRef)value, kAXValueCGSizeType, &size)) {
				result = malloc(64);
				if (result) {
					snprintf(result, 64, "{%.1f, %.1f}", size.width, size.height);
				}
			}
		}
	}

	CFRelease(value);
	return result;
}

/// Free string allocated by NeruGetElementAttribute
/// @param str String to free
void NeruFreeString(char *str) {
	if (str)
		free(str);
}

/// Release element reference
/// @param element Element reference
void NeruReleaseElement(void *element) {
	if (element) {
		CFRelease((AXUIElementRef)element);
	}
}

/// Retain element reference
/// @param element Element reference
void NeruRetainElement(void *element) {
	if (element) {
		CFRetain((AXUIElementRef)element);
	}
}

#pragma mark - Identity Functions

/// Get element hash
/// @param element Element reference
/// @return Element hash value
unsigned long NeruGetElementHash(void *element) {
	if (!element)
		return 0;

	return CFHash((AXUIElementRef)element);
}

/// Check if two elements are equal
/// @param element1 First element reference
/// @param element2 Second element reference
/// @return 1 if equal, 0 otherwise
int NeruAreElementsEqual(void *element1, void *element2) {
	if (!element1 || !element2)
		return element1 == element2;

	return CFEqual((AXUIElementRef)element1, (AXUIElementRef)element2) ? 1 : 0;
}
