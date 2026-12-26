import React, {
  useEffect,
  useRef,
  useState,
  useCallback,
  useMemo,
} from "react";
import {
  defineMessages,
  FormattedMessage,
  MessageDescriptor,
  useIntl,
} from "react-intl";
import { Nav, Navbar, Button, Dropdown } from "react-bootstrap";
import { LinkContainer } from "react-router-bootstrap";
import { Link, NavLink, useLocation, useHistory } from "react-router-dom";
import Mousetrap from "mousetrap";

import SessionUtils from "src/utils/session";
import { Icon } from "src/components/Shared/Icon";
import { useConfigurationContext } from "src/hooks/Config";
import { ManualStateContext } from "./Help/context";
import { SettingsButton } from "./SettingsButton";
import { NavIcon, NavIconName } from "./NavIcons";
import {
  faBars,
  faSearch,
  faQuestionCircle,
  faSignOutAlt,
  faTimes,
  faUser,
} from "@fortawesome/free-solid-svg-icons";
import { baseURL } from "src/core/createClient";
import { PatchComponent } from "src/patch";
import {
  mutateMetadataAutoTag,
  mutateMetadataCleanUpTitles,
  mutateMetadataScan,
} from "src/core/StashService";
import { useFindSavedFilters } from "src/core/StashService";
import { useToast } from "src/hooks/Toast";
import { withoutTypename } from "src/utils/data";
import * as GQL from "src/core/generated-graphql";
import { queryFindPerformersForSelect } from "src/core/StashService";
import { ListFilterModel } from "src/models/list-filter/filter";
import NavUtils from "src/utils/navigation";
import { useDebounce } from "src/hooks/debounce";
import PerformerStashBoxModal, {
  IStashBox,
} from "./Performers/PerformerDetails/PerformerStashBoxModal";
import { stashboxDisplayName } from "src/utils/stashbox";

interface IMenuItem {
  name: string;
  message: MessageDescriptor;
  href: string;
  icon: NavIconName;
  hotkey: string;
  userCreatable?: boolean;
}
const messages = defineMessages({
  scenes: {
    id: "scenes",
    defaultMessage: "Scenes",
  },
  images: {
    id: "images",
    defaultMessage: "Images",
  },
  groups: {
    id: "groups",
    defaultMessage: "Groups",
  },
  markers: {
    id: "markers",
    defaultMessage: "Markers",
  },
  performers: {
    id: "performers",
    defaultMessage: "Performers",
  },
  studios: {
    id: "studios",
    defaultMessage: "Studios",
  },
  categories: {
    id: "categories",
    defaultMessage: "Categories",
  },
  browseCategories: {
    id: "categories.browse",
    defaultMessage: "Browse Categories",
  },
  tags: {
    id: "tags",
    defaultMessage: "Tags",
  },
  galleries: {
    id: "galleries",
    defaultMessage: "Galleries",
  },
  sceneTagger: {
    id: "sceneTagger",
    defaultMessage: "Scene Tagger",
  },
  recents: {
    id: "recents",
    defaultMessage: "Recents",
  },
  statistics: {
    id: "statistics",
    defaultMessage: "Statistics",
  },
});

const allMenuItems: IMenuItem[] = [
  {
    name: "scenes",
    message: messages.scenes,
    href: "/scenes",
    icon: "scenes",
    hotkey: "g s",
  },
  {
    name: "images",
    message: messages.images,
    href: "/images",
    icon: "images",
    hotkey: "g i",
  },
  {
    name: "groups",
    message: messages.groups,
    href: "/groups",
    icon: "groups",
    hotkey: "g v",
    userCreatable: true,
  },
  {
    name: "markers",
    message: messages.markers,
    href: "/scenes/markers",
    icon: "markers",
    hotkey: "g k",
  },
  {
    name: "galleries",
    message: messages.galleries,
    href: "/galleries",
    icon: "galleries",
    hotkey: "g l",
    userCreatable: true,
  },
  {
    name: "performers",
    message: messages.performers,
    href: "/performers",
    icon: "performers",
    hotkey: "g p",
    userCreatable: true,
  },
  {
    name: "studios",
    message: messages.studios,
    href: "/studios",
    icon: "studios",
    hotkey: "g u",
    userCreatable: true,
  },
  {
    name: "tags",
    message: messages.tags,
    href: "/tags",
    icon: "tags",
    hotkey: "g t",
    userCreatable: true,
  },
];

const newPathsList = allMenuItems
  .filter((item) => item.userCreatable)
  .map((item) => item.href);

const MainNavbarMenuItems = PatchComponent(
  "MainNavBar.MenuItems",
  (props: React.PropsWithChildren<{}>) => {
    return <Nav>{props.children}</Nav>;
  }
);

const MainNavbarUtilityItems = PatchComponent(
  "MainNavBar.UtilityItems",
  (props: React.PropsWithChildren<{}>) => {
    return <>{props.children}</>;
  }
);

// Ctrl+K / Cmd+K opens the command palette (App.tsx); the search field shows it.
const searchShortcut =
  typeof navigator !== "undefined" &&
  /Mac|iPhone|iPad|iPod/i.test(navigator.userAgent)
    ? "⌘K"
    : "Ctrl K";

// Avatar button and its menu. Settings and Log out live here rather than in
// the icon row. The avatar shows the account's photo (Settings > Users) when it
// has one, else its initial, or a person glyph when there is no login
// (authentication disabled).
const AccountMenu: React.FC<{
  username?: string;
  imagePath?: string | null;
  loggedIn: boolean;
  onSelect: () => void;
}> = ({ username, imagePath, loggedIn, onSelect }) => {
  const intl = useIntl();
  const label = username || intl.formatMessage({ id: "account" });
  // Fall back to the initial if the photo fails to load.
  const [imageFailed, setImageFailed] = useState(false);
  useEffect(() => setImageFailed(false), [imagePath]);
  const showImage = !!imagePath && !imageFailed;

  return (
    <Dropdown className="nav-utility nav-account" drop="down">
      <Dropdown.Toggle
        id="nav-account-toggle"
        as="button"
        type="button"
        className={showImage ? "nav-avatar has-image" : "nav-avatar"}
        title={label}
        aria-label={label}
      >
        {showImage ? (
          <img src={imagePath!} alt="" onError={() => setImageFailed(true)} />
        ) : username ? (
          username.charAt(0).toUpperCase()
        ) : (
          <NavIcon name="user" />
        )}
      </Dropdown.Toggle>
      <Dropdown.Menu alignRight>
        <LinkContainer exact to="/settings">
          <Dropdown.Item onClick={onSelect}>
            <NavIcon name="settings" />
            {intl.formatMessage({ id: "settings" })}
          </Dropdown.Item>
        </LinkContainer>
        {loggedIn && (
          <Dropdown.Item href={`${baseURL}logout`}>
            <NavIcon name="logout" />
            {intl.formatMessage({ id: "actions.logout" })}
          </Dropdown.Item>
        )}
      </Dropdown.Menu>
    </Dropdown>
  );
};

// Categories navbar dropdown: "Browse Categories" opens the /categories hub;
// below it, quick links to each category tag (child of the "Categories" tag)
// go to that tag's scenes, then quick links apply each scene-mode Saved Filter.
const CategoriesNavItem: React.FC = () => {
  const intl = useIntl();
  const location = useLocation();
  const onCategories = location.pathname.replace(/\/$/, "") === "/categories";
  const { configuration } = useConfigurationContext();
  const { data } = useFindSavedFilters(GQL.FilterMode.Scenes);

  const savedFilters = data?.findSavedFilters ?? [];

  // Resolve the parent "Categories" tag, then list its children.
  const { data: parentData } = GQL.useFindTagsQuery({
    variables: {
      filter: { per_page: 1 },
      tag_filter: {
        name: { value: "Categories", modifier: GQL.CriterionModifier.Equals },
      },
    },
  });
  const parentId = parentData?.findTags.tags[0]?.id;

  const { data: childData } = GQL.useFindTagsQuery({
    skip: !parentId,
    variables: {
      filter: {
        per_page: -1,
        sort: "name",
        direction: GQL.SortDirectionEnum.Asc,
      },
      tag_filter: {
        parents: {
          value: parentId ? [parentId] : [],
          modifier: GQL.CriterionModifier.Includes,
          depth: 0,
        },
      },
    },
  });
  const categoryTags = childData?.findTags.tags ?? [];

  function savedFilterUrl(f: GQL.SavedFilterDataFragment) {
    const lfm = new ListFilterModel(
      GQL.FilterMode.Scenes,
      configuration ?? undefined
    );
    lfm.currentPage = 1;
    lfm.searchTerm = "";
    lfm.configureFromSavedFilter(f);
    lfm.randomSeed = -1;
    return `/scenes?${lfm.makeQueryParameters()}`;
  }

  return (
    <Nav.Link
      as="div"
      eventKey="/categories"
      className="col-4 col-sm-3 col-md-2 col-lg-auto"
    >
      <Dropdown className="categories-nav-dropdown">
        <Dropdown.Toggle
          variant="secondary"
          className={
            "minimal p-4 p-xl-2 d-flex d-xl-inline-block flex-column justify-content-between align-items-center" +
            // the hub page is this tab's route; the dropdown has no href for
            // react-router to match, unlike the other tabs
            (onCategories ? " active" : "")
          }
          aria-current={onCategories ? "page" : undefined}
        >
          <NavIcon name="layers" className="nav-menu-icon" />
          <span>{intl.formatMessage(messages.categories)}</span>
        </Dropdown.Toggle>
        <Dropdown.Menu>
          <LinkContainer exact to="/categories">
            <Dropdown.Item>
              {intl.formatMessage(messages.browseCategories)}
            </Dropdown.Item>
          </LinkContainer>
          {categoryTags.length > 0 && <Dropdown.Divider />}
          {categoryTags.map((t) => (
            <LinkContainer key={t.id} to={NavUtils.makeTagScenesUrl(t)}>
              <Dropdown.Item>{t.name}</Dropdown.Item>
            </LinkContainer>
          ))}
          {savedFilters.length > 0 && <Dropdown.Divider />}
          {savedFilters.map((f) => (
            <LinkContainer key={f.id} to={savedFilterUrl(f)}>
              <Dropdown.Item>{f.name}</Dropdown.Item>
            </LinkContainer>
          ))}
        </Dropdown.Menu>
      </Dropdown>
    </Nav.Link>
  );
};

export const MainNavbar: React.FC = () => {
  const history = useHistory();
  const location = useLocation();
  const { configuration } = useConfigurationContext();
  const { data: meData } = GQL.useMeQuery();
  const { openManual } = React.useContext(ManualStateContext);
  const Toast = useToast();

  const [expanded, setExpanded] = useState(false);

  // Show all menu items by default, unless config says otherwise
  const menuItems = useMemo(() => {
    let cfgMenuItems = configuration?.interface.menuItems;
    if (!cfgMenuItems) {
      return allMenuItems;
    }

    // translate old movies menu item to groups
    cfgMenuItems = cfgMenuItems.map((item) => {
      if (item === "movies") {
        return "groups";
      }
      return item;
    });

    return allMenuItems.filter((menuItem) =>
      cfgMenuItems!.includes(menuItem.name)
    );
  }, [configuration]);

  // react-bootstrap typing bug
  const navbarRef = useRef<HTMLElement | null>(null);
  const intl = useIntl();

  const maybeCollapse = useCallback(
    (event: Event) => {
      if (
        navbarRef.current &&
        event.target instanceof Node &&
        !navbarRef.current.contains(event.target)
      ) {
        setExpanded(false);
      }
    },
    [setExpanded]
  );

  useEffect(() => {
    if (expanded) {
      document.addEventListener("click", maybeCollapse);
      document.addEventListener("touchstart", maybeCollapse);
    }
    return () => {
      document.removeEventListener("click", maybeCollapse);
      document.removeEventListener("touchstart", maybeCollapse);
    };
  }, [expanded, maybeCollapse]);

  const goto = useCallback(
    (page: string) => {
      history.push(page);
      if (document.activeElement instanceof HTMLElement) {
        document.activeElement.blur();
      }
    },
    [history]
  );

  const pathname = location.pathname.replace(/\/$/, "");
  let newPath = newPathsList.includes(pathname) ? `${pathname}/new` : null;
  if (newPath !== null) {
    let queryParam = new URLSearchParams(location.search).get("q");
    if (queryParam) {
      newPath += "?q=" + encodeURIComponent(queryParam);
    }
  }

  // set up hotkeys
  useEffect(() => {
    Mousetrap.bind("?", () => openManual());
    Mousetrap.bind("g z", () => goto("/settings"));

    menuItems.forEach((item) =>
      Mousetrap.bind(item.hotkey, () => goto(item.href))
    );

    if (newPath) {
      Mousetrap.bind("n", () => history.push(String(newPath)));
    }

    return () => {
      Mousetrap.unbind("?");
      Mousetrap.unbind("g z");
      menuItems.forEach((item) => Mousetrap.unbind(item.hotkey));

      if (newPath) {
        Mousetrap.unbind("n");
      }
    };
  });

  function maybeRenderLogout() {
    if (SessionUtils.isLoggedIn()) {
      const username = meData?.me?.username;
      return (
        <Button
          className="minimal logout-button d-flex align-items-center"
          href={`${baseURL}logout`}
          title={
            username
              ? `${intl.formatMessage({ id: "actions.logout" })} (${username})`
              : intl.formatMessage({ id: "actions.logout" })
          }
        >
          <Icon icon={faSignOutAlt} />
        </Button>
      );
    }
  }

  const handleDismiss = useCallback(() => setExpanded(false), [setExpanded]);
  const [performerQuery, setPerformerQuery] = useState("");
  const [performerResults, setPerformerResults] = useState<
    GQL.FindPerformersForSelectQuery["findPerformers"]["performers"]
  >([]);
  const [performerLoading, setPerformerLoading] = useState(false);
  const [showPerformerResults, setShowPerformerResults] = useState(false);
  const [activePerformerIndex, setActivePerformerIndex] = useState(-1);
  const [showStashBoxModal, setShowStashBoxModal] = useState(false);
  const [stashBoxModalQuery, setStashBoxModalQuery] = useState("");

  function getDefaultScanOptions(): GQL.ScanMetadataInput {
    return {
      scanGenerateCovers: true,
      scanGeneratePreviews: false,
      scanGenerateImagePreviews: false,
      scanGenerateSprites: false,
      scanGeneratePhashes: false,
      scanGenerateThumbnails: false,
      scanGenerateClipPreviews: false,
    };
  }

  async function runScan(paths?: string[]) {
    try {
      const uiScanDefaults = configuration?.ui?.taskDefaults?.scan as
        | GQL.ScanMetadataInput
        | undefined;
      const scanDefaults = uiScanDefaults
        ? withoutTypename(uiScanDefaults)
        : configuration?.defaults?.scan
        ? withoutTypename(configuration.defaults.scan)
        : undefined;

      const scanInput = {
        ...(scanDefaults ?? getDefaultScanOptions()),
        ...(paths ? { paths } : {}),
      };

      await mutateMetadataScan(scanInput);
      Toast.success(
        intl.formatMessage(
          { id: "config.tasks.added_job_to_queue" },
          { operation_name: intl.formatMessage({ id: "actions.scan" }) }
        )
      );
    } catch (e) {
      Toast.error(e);
    }
  }

  // The navbar's Auto Tag and CleanUp only cover the "Organized" library.
  // Throws when there isn't one, rather than falling back to every library.
  function getOrganizedPaths() {
    const paths = (configuration?.general.stashes ?? [])
      .map((s) => s.path)
      .filter((p) => /(^|[\\/])organized[\\/]*$/i.test(p));
    if (!paths.length) {
      throw new Error('No library folder named "Organized" is configured');
    }
    return paths;
  }

  // Same defaults as Settings > Tasks > Auto Tag: the saved UI task
  // defaults, then the system defaults, then every performer/studio/tag.
  async function runAutoTag() {
    try {
      const uiAutoTagDefaults = configuration?.ui?.taskDefaults?.autoTag as
        | GQL.AutoTagMetadataInput
        | undefined;
      const autoTagInput = uiAutoTagDefaults
        ? uiAutoTagDefaults
        : configuration?.defaults?.autoTag
        ? withoutTypename(configuration.defaults.autoTag)
        : { performers: ["*"], studios: ["*"], tags: ["*"] };

      await mutateMetadataAutoTag({
        ...autoTagInput,
        paths: getOrganizedPaths(),
      });
      Toast.success(
        intl.formatMessage(
          { id: "config.tasks.added_job_to_queue" },
          { operation_name: intl.formatMessage({ id: "actions.auto_tag" }) }
        )
      );
    } catch (e) {
      Toast.error(e);
    }
  }

  async function runCleanUpTitles() {
    try {
      await mutateMetadataCleanUpTitles(getOrganizedPaths());
      Toast.success(
        intl.formatMessage(
          { id: "config.tasks.added_job_to_queue" },
          {
            operation_name: intl.formatMessage({
              id: "actions.cleanup_titles",
            }),
          }
        )
      );
    } catch (e) {
      Toast.error(e);
    }
  }

  const stashes = configuration?.general.stashes ?? [];

  const debouncedSearchPerformers = useDebounce(async (value: string) => {
    if (!value.trim()) {
      setPerformerResults([]);
      setActivePerformerIndex(-1);
      return;
    }

    const filter = new ListFilterModel(GQL.FilterMode.Performers);
    filter.searchTerm = value;
    filter.currentPage = 1;
    filter.itemsPerPage = 10;
    filter.sortBy = "name";
    filter.sortDirection = GQL.SortDirectionEnum.Asc;

    setPerformerLoading(true);
    try {
      const query = await queryFindPerformersForSelect(filter);
      setPerformerResults(query.data.findPerformers.performers.slice());
      setActivePerformerIndex(0);
    } catch {
      setPerformerResults([]);
      setActivePerformerIndex(-1);
    } finally {
      setPerformerLoading(false);
    }
  }, 250);

  useEffect(() => {
    debouncedSearchPerformers(performerQuery);
    return () => {
      debouncedSearchPerformers.cancel();
    };
  }, [debouncedSearchPerformers, performerQuery]);

  function onPerformerResultSelect(performerId: string) {
    setShowPerformerResults(false);
    setPerformerQuery("");
    history.push(`/performers/${performerId}`);
  }

  function onPerformerKeyDown(event: React.KeyboardEvent<HTMLInputElement>) {
    if (!showPerformerResults || performerResults.length === 0) {
      return;
    }

    if (event.key === "ArrowDown") {
      event.preventDefault();
      setActivePerformerIndex((prev) =>
        Math.min(prev + 1, performerResults.length - 1)
      );
    } else if (event.key === "ArrowUp") {
      event.preventDefault();
      setActivePerformerIndex((prev) => Math.max(prev - 1, 0));
    } else if (event.key === "Enter" && activePerformerIndex >= 0) {
      event.preventDefault();
      const performer = performerResults[activePerformerIndex];
      if (performer) {
        onPerformerResultSelect(performer.id);
      }
    } else if (event.key === "Escape") {
      setShowPerformerResults(false);
    }
  }

  const stashBoxes = configuration?.general.stashBoxes ?? [];

  function onSearchStashDB() {
    setStashBoxModalQuery(performerQuery.trim());
    setShowPerformerResults(false);
    setShowStashBoxModal(true);
  }

  function onStashBoxPerformerSelected(performer: GQL.ScrapedPerformer) {
    setShowStashBoxModal(false);
    setPerformerQuery("");
    history.push("/performers/new", {
      scrapeResult: performer,
      stashBoxEndpoint: stashBoxes[0].endpoint,
    });
  }

  // The persistent cluster (account = true) folds Settings and Log out into the
  // account menu. The copy inside the collapsed menu keeps them as buttons.
  function renderUtilityButtons(account: boolean) {
    return (
      <>
        <div className="nav-utility navbar-performer-search">
          <NavIcon name="search" className="navbar-performer-search-icon" />
          <input
            className="form-control form-control-sm"
            placeholder={intl.formatMessage({ id: "actions.search" })}
            aria-label={intl.formatMessage({ id: "actions.search" })}
            value={performerQuery}
            onFocus={() => setShowPerformerResults(true)}
            onBlur={() => {
              setTimeout(() => setShowPerformerResults(false), 150);
            }}
            onChange={(event) => setPerformerQuery(event.target.value)}
            onKeyDown={onPerformerKeyDown}
          />
          <kbd className="navbar-search-kbd" aria-hidden="true">
            {searchShortcut}
          </kbd>
          {showPerformerResults && performerQuery.trim() && (
            <div className="navbar-performer-search-results">
              {performerLoading && (
                <div className="navbar-performer-search-item">
                  <FormattedMessage
                    id="loading.generic"
                    defaultMessage="Loading..."
                  />
                </div>
              )}
              {!performerLoading && performerResults.length === 0 && (
                <>
                  <div className="navbar-performer-search-item">
                    <FormattedMessage
                      id="no_results_found"
                      defaultMessage="No performers found"
                    />
                  </div>
                  {stashBoxes.length > 0 && (
                    <button
                      className="navbar-performer-search-item navbar-stashdb-search"
                      type="button"
                      onMouseDown={onSearchStashDB}
                    >
                      <Icon icon={faSearch} className="mr-2" />
                      Search {stashboxDisplayName(stashBoxes[0].name, 0)} for
                      &ldquo;{performerQuery.trim()}&rdquo;
                    </button>
                  )}
                </>
              )}
              {!performerLoading &&
                performerResults.map((performer, index) => (
                  <button
                    key={performer.id}
                    className={
                      "navbar-performer-search-item" +
                      (index === activePerformerIndex ? " is-active" : "")
                    }
                    type="button"
                    onMouseDown={() => onPerformerResultSelect(performer.id)}
                  >
                    {performer.image_path ? (
                      <img
                        className="navbar-performer-search-thumb"
                        src={performer.image_path}
                        alt=""
                        loading="lazy"
                      />
                    ) : (
                      <span className="navbar-performer-search-thumb navbar-performer-search-thumb--placeholder">
                        <Icon icon={faUser} />
                      </span>
                    )}
                    <span className="navbar-performer-search-name">
                      {performer.name}
                    </span>
                  </button>
                ))}
            </div>
          )}
          {showStashBoxModal && stashBoxes.length > 0 && (
            <PerformerStashBoxModal
              instance={{ ...stashBoxes[0], index: 0 }}
              name={stashBoxModalQuery}
              onHide={() => setShowStashBoxModal(false)}
              onSelectPerformer={onStashBoxPerformerSelected}
            />
          )}
        </div>
        <NavLink
          className="nav-utility nav-recents"
          exact
          to={{
            pathname: "/scenes",
            search: "?sortby=created_at&sortdir=desc&perPage=10&disp=3",
          }}
          onClick={handleDismiss}
        >
          <Button
            className="minimal d-flex align-items-center h-100"
            title={intl.formatMessage(messages.recents)}
          >
            <NavIcon name="recent" />
          </Button>
        </NavLink>
        <Dropdown className="nav-utility nav-tasks-dropdown" drop="down">
          <Dropdown.Toggle
            as={Button}
            className="minimal d-flex align-items-center h-100"
            title={intl.formatMessage({ id: "config.categories.tasks" })}
          >
            <NavIcon name="tasks" />
          </Dropdown.Toggle>
          <Dropdown.Menu>
            <Dropdown.Item
              onClick={() => {
                handleDismiss();
                runAutoTag();
              }}
            >
              <FormattedMessage id="actions.auto_tag" />
            </Dropdown.Item>
            <Dropdown.Item
              onClick={() => {
                handleDismiss();
                runCleanUpTitles();
              }}
            >
              <FormattedMessage id="actions.cleanup_titles" />
            </Dropdown.Item>
          </Dropdown.Menu>
        </Dropdown>
        <Dropdown className="nav-utility nav-scan-dropdown" drop="down">
          <Dropdown.Toggle
            as={Button}
            className="minimal d-flex align-items-center h-100"
            title={intl.formatMessage({ id: "actions.scan" })}
          >
            <NavIcon name="storage" />
          </Dropdown.Toggle>
          <Dropdown.Menu>
            <Dropdown.Item
              onClick={() => {
                handleDismiss();
                runScan();
              }}
            >
              <FormattedMessage
                id="actions.scan_all"
                defaultMessage="Scan All Libraries"
              />
            </Dropdown.Item>
            {stashes.length > 0 && <Dropdown.Divider />}
            {stashes.map((stash) => (
              <Dropdown.Item
                key={stash.path}
                onClick={() => {
                  handleDismiss();
                  runScan([stash.path]);
                }}
              >
                {stash.path}
              </Dropdown.Item>
            ))}
          </Dropdown.Menu>
        </Dropdown>
        {!account && (
          <NavLink
            className="nav-utility"
            exact
            to="/settings"
            onClick={handleDismiss}
          >
            <SettingsButton />
          </NavLink>
        )}
        <Button
          className="nav-utility minimal"
          onClick={() => openManual()}
          title={intl.formatMessage({ id: "help" })}
        >
          <Icon icon={faQuestionCircle} />
        </Button>
        {account ? (
          <AccountMenu
            username={meData?.me?.username}
            imagePath={meData?.me?.image_path}
            loggedIn={SessionUtils.isLoggedIn()}
            onSelect={handleDismiss}
          />
        ) : (
          maybeRenderLogout()
        )}
      </>
    );
  }

  return (
    <>
      <Navbar
        collapseOnSelect
        fixed="top"
        variant="dark"
        bg="dark"
        className="top-nav"
        expand="xl"
        expanded={expanded}
        onToggle={setExpanded}
        ref={navbarRef}
      >
        <Navbar.Collapse className="bg-dark order-sm-1">
          <MainNavbarMenuItems>
            {menuItems.map(({ name, href, icon, message }) => (
              <React.Fragment key={href}>
                <Nav.Link
                  eventKey={href}
                  as="div"
                  className="col-4 col-sm-3 col-md-2 col-lg-auto"
                >
                  <LinkContainer activeClassName="active" exact to={href}>
                    <Button className="minimal p-4 p-xl-2 d-flex d-xl-inline-block flex-column justify-content-between align-items-center">
                      <NavIcon name={icon} className="nav-menu-icon" />
                      <span>{intl.formatMessage(message)}</span>
                    </Button>
                  </LinkContainer>
                </Nav.Link>
                {name === "studios" && <CategoriesNavItem />}
              </React.Fragment>
            ))}
          </MainNavbarMenuItems>
          <Nav>
            <MainNavbarUtilityItems>
              {renderUtilityButtons(false)}
            </MainNavbarUtilityItems>
          </Nav>
        </Navbar.Collapse>

        <Navbar.Brand as="div" onClick={handleDismiss}>
          <Link to="/">
            <Button className="minimal brand-link d-inline-block">Stash</Button>
          </Link>
        </Navbar.Brand>

        <Nav className="navbar-buttons flex-row ml-auto order-xl-2">
          {!!newPath && (
            <div className="mr-2">
              <Link to={newPath}>
                <Button variant="primary">
                  <FormattedMessage id="new" defaultMessage="New" />
                </Button>
              </Link>
            </div>
          )}
          <MainNavbarUtilityItems>
            {renderUtilityButtons(true)}
          </MainNavbarUtilityItems>
          <Navbar.Toggle className="nav-menu-toggle ml-sm-2">
            <Icon icon={expanded ? faTimes : faBars} />
          </Navbar.Toggle>
        </Nav>
      </Navbar>
    </>
  );
};
