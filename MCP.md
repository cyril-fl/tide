# MCP : donner les notes à un agent

`tide mcp` est la troisième façade sur les notes, à côté de la CLI et de l'API : un serveur MCP qui
donne à un agent (Claude Code, Claude Desktop, tout client MCP) des outils pour chercher, lire,
écrire, ranger et supprimer les notes d'un compte, avec leurs fichiers, leur historique et leurs liens.

`tide mcp` n'écoute sur aucun port et n'a pas de routes. C'est un client de l'API,
comme le reste de la CLI : chaque outil devient une requête au serveur, avec le jeton de la session.
Pour un agent qui ne peut pas lancer de commande, l'app Claude sur téléphone ou ChatGPT par exemple, le serveur sert
les mêmes outils en HTTP, authentifiés par un jeton d'API ou une connexion OAuth : section 4. Les trois points à comprendre sont donc ailleurs : **comment l'agent le lance**,
**pour quel compte il agit**, et **ce qu'il peut faire**.

## 1. Comment l'agent le lance

Le transport est **stdio** : le client MCP démarre `tide mcp` comme sous-processus et échange du
JSON-RPC sur son entrée et sa sortie standard. Rien d'autre ne doit être écrit sur stdout, ce qui
casserait le dialogue.

Conséquence : **on ne lance pas `tide mcp` à la main** pour s'en servir. C'est le client qui le
démarre, l'arrête et parle avec lui. Il faut donc seulement le déclarer chez le client, et le faire
tourner là où le serveur est joignable (voir « Vérifier que ça marche » pour le tester sans client).

### Le binaire `tide`

`go install github.com/cyril-fl/tide/v2/cmd/tide@latest` l'installe dans `$(go env GOPATH)/bin`.
Chez un client MCP, donne-le en chemin absolu : un client lancé depuis le Finder n'a pas le `PATH` du
shell.

```sh
echo "$(go env GOPATH)/bin/tide"   # le chemin à donner au client
```

### L'environnement : en général, n'en donner aucun

`tide mcp` n'a besoin que de la session de `tide login` (section 2) : ni base, ni `TIDE_SECRET`, ni
Silo de son côté, tout passe par le serveur. Si `tide whoami` répond dans un terminal, le MCP
marchera **sans aucune variable** chez le client :

```sh
claude mcp add tide -- "$(go env GOPATH)/bin/tide" mcp
```

Codex (`~/.codex/config.toml`) :

```toml
[mcp_servers.tide]
command = "/Users/<moi>/go/bin/tide"   # le chemin donné par la commande plus haut
args = ["mcp"]
```

`.mcp.json` ou Claude Desktop :

```json
{
  "mcpServers": {
    "tide": { "command": "/Users/<moi>/go/bin/tide", "args": ["mcp"] }
  }
}
```

**Le piège : une variable donnée par le client gagne toujours sur `~/.config/tide/session.json`.**
Un bloc `env` recopié d'une autre installation, avec un `TIDE_URL` ou un `TIDE_SESSION`, envoie
donc le MCP vers un autre serveur ou un autre compte, même si la session de la machine est juste.

Les variables de la base (`POSTGRES_*`, `PORT`, `TIDE_SECRET`) et de Silo (`S3_*`) ne servent plus à
`tide mcp` : elles ne regardent que le serveur et les commandes d'admin.

## 2. Pour quel compte il agit

Il n'y a **ni port, ni jeton, ni mot de passe à passer** dans sa configuration. `tide mcp` parle à
l'API comme le reste de la CLI, au serveur et pour le compte de la **session CLI de la machine** —
l'URL et le jeton écrits par `tide login <url>` dans `~/.config/tide/session.json`, en `0600`.

L'agent n'est donc jamais « connecté » à quoi que ce soit, et ne voit ni mot de passe ni jeton : il
appelle `create_item`, et le serveur agit déjà pour le compte. La seule chose à faire est un
`tide login`, **une fois**, sur la machine et sous l'utilisateur Unix qui lancera l'agent :

```sh
tide login https://notes.example.ts.net
```

Comme `gh auth login`, il affiche un code et la page de l'app web où l'autoriser (ouverte dans le
navigateur quand il y en a un), attend la réponse, puis garde le serveur et un jeton de la CLI.

- La session est **par utilisateur Unix**, pas par machine : si l'agent tourne sous un utilisateur de
  service ou sous `root`, c'est sous celui-là qu'il faut se connecter.
- Le jeton de la CLI vit **un an** et apparaît dans Réglages > Compte, d'où il se révoque.
  Révoqué ou expiré, le jeton sort du fichier (le serveur y reste), les outils répondent
  `the session expired or was revoked: run tide login`, et il suffit de refaire `tide login`, sans
  URL. Sans session du tout, `tide mcp` ne démarre pas (`not logged in: run tide login`) et le
  client l'annonce en échec.
- `tide logout` révoque le jeton et l'enlève du fichier : à ne pas lancer sur une machine dont un
  agent dépend.

### Quand on ne peut pas se connecter là où l'agent tourne

Un agent dans un conteneur ou hébergé ailleurs n'a pas de shell pour `tide login`, ni de home
persistant pour le fichier. Il prend alors un **jeton d'API** dans **`TIDE_SESSION`** et le serveur
dans **`TIDE_URL`**, lues avant le fichier (le fichier reste le cas normal). Le jeton se crée dans
Réglages > Compte de l'app, ou par `tide add token "Agent conteneur" --expires 30d` (section 4). Il
n'est lié à aucune machine (la base n'en garde que le hash), il se donne donc à l'agent par son
environnement :

```sh
TIDE_URL=https://notes.example.ts.net TIDE_SESSION='<le-jeton>' tide mcp
```

- Il vit jusqu'à son expiration, choisie à sa création.
- Pour le couper : `TIDE_SESSION='<le-jeton>' tide logout`, ou Réglages. Seul ce jeton part, le
  fichier de la machine reste.

**Ce jeton ouvre le compte entier.** Il se traite comme un mot de passe : il ne va **pas** dans un
`.mcp.json`, un `config.toml` ou tout fichier versionné, ni dans le bloc `env` d'un client dont la
configuration se partage. Il se donne par le gestionnaire de secrets de la plateforme qui héberge
l'agent (secret de conteneur, variable chiffrée du CI), ou par l'environnement du shell qui lance le
client.

### Ce que ça implique

Tout agent capable de lancer `tide mcp` sur cette machine a **tous les droits du compte connecté**,
écriture et suppression comprises. La garantie est celle de l'utilisateur Unix, exactement comme pour
`tide show note`. Il n'y a ni compte réservé aux agents, ni droits en lecture seule, ni partage
entre comptes : c'est le compte, en entier. La lecture seule existe pour le MCP en HTTP seulement, avec
un jeton d'API ou une connexion OAuth en lecture seule (section 4).

## 3. Ce qu'il peut faire

À la connexion, l'agent reçoit les vingt-quatre outils avec leur description et leur schéma, puis travaille
en langage naturel : « range mes notes de réunion de novembre dans /Travail/Réunions » devient un
`search_notes`, un `create_item`, puis une suite de `move_item`.

Le serveur lui donne aussi des consignes, que Claude Code met dans son prompt système (`cli/cmd-mcp/instructions.go`),
réduites à l'essentiel depuis #300 : une note se désigne par son uuid ou son chemin, un chemin partagé par plusieurs
notes par leurs uuid (`search_notes` avec `list=duplicates` les trouve), un tag sans `#` ; lire le moins possible
(filtrer sur le serveur, aperçu avec `read_notes` et `truncate`, pages de 50) ; ne jamais réécrire une note pour en
changer une partie (`tag_notes`, `edit_note` avec `old`, `section` ou `title`). Les recettes par tâche, celles du banc
d'essai #198 (un seul `tag_notes` par lot, `dry_run` et `summary`, notes verrouillées, nettoyage…), sont dans les skills
livrés, auxquels les consignes renvoient.
Avec un jeton en lecture seule, les consignes d'écriture sont retirées. Les sous-agents de Claude Code ne les
reçoivent pas (vérifié le 2026-11-17) : les consignes demandent à l'agent principal de leur passer ce qu'il leur faut.

| Outil | Ce qu'il fait |
|---|---|
| `search_notes` | Les notes dont le titre ou le contenu contient `text`, avec la ligne trouvée, et leur total : les 50 premières, ou `limit` (0 pour toutes) et `offset`. Les filtres, avec ou sans texte, valent tous ensemble : `tags` (tous ces tags), `tags_any` (au moins un), `tags_not` (aucun), par nom (`Idée ET (Cuisine OU Boisson)` = `tags [Idée]` + `tags_any [Cuisine, Boisson]`), `folders` (dans l'un de ces dossiers ou leurs sous-dossiers), `folders_not` (hors de ces dossiers et de leurs sous-dossiers), `text_not` (le titre et le contenu ne contiennent pas ce texte, casse ignorée), `max_length` (au plus N caractères, ligne de titre comprise), `untagged` (sans tag), `edited_before` (modifiées avant un jour ou un instant, les plus anciennes d'abord sans texte) et `empty_sections` (un titre suivi de rien jusqu'au titre suivant de même niveau ou supérieur, ou jusqu'à la fin : section annoncée et jamais remplie, une ligne de `#tags` seule ne comptant pas, du code si ; chaque note trouvée liste ces titres dans `empty_sections`). À la place d'une recherche, `list` : `recent` (les 20 notes modifiées en dernier, dans `recent`), `pinned` (les notes et dossiers épinglés, dans `pinned` `{id, kind, title, path}`), `duplicates` (les notes qui portent le même titre, en `groups` `{key, notes: [{id, path, updated_at, length}]}`) ou `same_path` (même titre dans le même dossier, dont le chemin est ambigu) ; `list` refuse un texte ou un filtre à côté |
| `read_notes` | Une ou plusieurs notes, 50 au plus, dans l'ordre demandé : contenu, chemin, tags (`[]` sans tag), dates, `length` et `truncated` ; `truncate` n'en rend que le début, coupé à la fin d'une ligne ou d'un mot (les `tags` restent entiers dans leur champ) ; ce que toutes ont en commun (`folder`, `created_at`, `updated_at`) est dit une fois dans `common` (leur chemin est alors `common.folder` + `name`, `name` omis quand c'est le titre) ; une seule introuvable fait échouer l'appel ; un fork donne aussi `fork_of` (l'uuid de son original) et, lu en entier (sans `truncate`), `base` (le texte de l'original dont il est parti) |
| `list_folder` | Les notes et dossiers directement dans un dossier : les 50 premiers, le total et `has_more`, ou `limit` et `offset` ; `dates` ajoute leurs dates ; sur chaque note, `tags`, `length` et `preview=N` ; avec `trash`, la corbeille à la place (dans `trash`), la dernière suppression d'abord, avec l'uuid que `restore_item` attend |
| `create_item` | Une note à partir de markdown (`content` : le premier titre devient le titre, les `#hashtags` des tags, `tags` s'y ajoute), plusieurs d'un coup avec `notes` (une liste de markdown à la place de `content`, rendues comme `read_notes` ; un échec garde les notes déjà créées et les nomme), ou un dossier à partir de `title` ; `folder` dit où, la racine sinon ; `pin` et `lock` épinglent et verrouillent les notes créées, comme `add note --pin --lock` ; `fork_of` (uuid ou chemin) crée à la place un fork de cette note à côté d'elle, de son texte actuel, comme `tide fork` (sans `folder`, `tags`, `pin` ni `lock`) : une réécriture proposée, relue et fusionnée dans l'app ou par `edit_note` `merge` |
| `edit_note` | Change une note, rendue sans son contenu, d'une seule façon : `content` remplace **tout** le contenu (`tags` s'y ajoute) ; `old` devient `new`, trouvé exactement une fois (plusieurs refusent avec le nombre, sauf `all` ; aucune refuse) ; `section` (les mots d'un titre) voit son corps remplacé par `new`, jusqu'au titre suivant de même niveau ou plus haut ; `title` change le titre comme le renommage de l'app (les `[[liens]]` suivent). Le titre et les tags suivent le nouveau texte, l'ancien va dans l'historique ; refuse une note verrouillée. `restore_version` (l'uuid d'une version de `note_history`) ramène ce texte à la place, comme `edit note --restore-version`, celui qu'il remplace gardé dans l'historique. `pin` et `lock` (`true` ou `false`) épinglent ou verrouillent, seuls sans toucher au texte ni à sa date, ou avec un changement : un passage s'écrit après `lock: false` et avant `lock: true`. `merge: true` sur un fork le fusionne dans son original par le serveur, comme `tide merge`, et rend l'original : avec des conflits, l'outil échoue en les listant (les lignes du fork et de l'original) sans rien écrire, et l'agent peut repasser `merge` avec le texte résolu en `content`, enregistré tel quel. Le fork part à la corbeille si le réglage `after_merge` du compte vaut `delete`, il reste sinon (`ask` vaut `keep` : l'outil ne peut pas poser la question). Pas de `rebase` ni d'`unmerge` côté MCP : la CLI les fait. `replaced` compte les remplacements |
| `rename_folder` | Le titre d'un dossier |
| `move_item` | Déplace des notes ou des dossiers (`items`, en un appel) ; un dossier emmène son contenu |
| `delete_item` | Met des notes à la corbeille (`items`, en un appel) ; des dossiers **et tout leur contenu** seulement avec `recursive` |
| `restore_item` | Ressort de la corbeille des notes ou des dossiers (`items`), avec ce qui y est parti en même temps |
| `tags` | Les notes portant un tag, avec leur chemin : les 50 premières et le total, ou `limit` et `offset`, `dates` ajoutant leurs dates ; sans tag, les tags du compte, les plus utilisés d'abord, `prefix` (début du nom, sans casse) et `min_notes` (au moins N notes) n'en gardant qu'une partie ; `similar` les rend à la place en groupes de tags proches (`similar`, chacun avec son nombre de notes) : même nom à la casse, aux accents ou au pluriel (s, x) près, ou à 1 faute de frappe dès 5 lettres, 2 dès 8, pour les fusionner ensuite avec `rename_tag` et `merge` |
| `tag_notes` | Ajoute ou retire des tags (`add`, `remove`) sur des notes sans envoyer leur contenu : seuls leurs `#tags` changent, chaque note changée garde son texte dans l'historique ; les tags manquants s'écrivent à la fin de la note, sur sa dernière ligne de tags ou une nouvelle. Un `#tag` se lit partout sauf dans du code (un bloc ```` ``` ```` fermé, des lignes indentées de 4 espaces ou d'une tabulation après une ligne vide, `` `en ligne` ``), un lien ou une adresse. Une note verrouillée, ou un tag qui ne serait pas lu là où il s'écrit, laisse la note telle quelle, avec l'erreur. Répond les compteurs `changed`, `unchanged`, `failed` et, par note, `id`, `title` et le diff des tags demandés (`added`, `already_present`, `removed`, `not_present`), `note` et `error` pour une note en échec. À la place de `notes`, les filtres de `search_notes` taguent toutes les notes qu'il trouverait ; `ops` (`[{notes, add, remove}, …]`) en ajoute d'autres groupes au même appel, dans la même transaction et dans l'ordre (chacun voit les précédents), la réponse donnant alors les compteurs de chacun dans `ops` et, par note, l'indice `op` de son groupe ; `dry_run` n'écrit rien et ajoute, par note, `diff` : les lignes du texte qui changent (`- ancienne`, `+ nouvelle`) ; `summary` ne garde que les compteurs et les notes en échec avec leur `error` (#236) |
| `rename_tag` | Renomme des tags (`tags`) vers un même nom (`to`), un à un dans l'ordre, sur toutes leurs notes, dans leur texte aussi ; vers un tag qui existe déjà, refuse, sauf avec `merge` qui les fusionne ; `dry_run` n'écrit rien et ajoute `changed`, le nombre de notes qu'il réécrirait, et ces `notes` (`id`, `title`, `path`, `diff`), que `summary` retire (#236) |
| `delete_tag` | Retire des tags (`tags`, en un appel) de toutes leurs notes ; une note qui ne contenait que lui part à la corbeille, sauf avec `keep_empty` qui la laisse vide. Répond `tags` (le tag supprimé), `changed` (les notes réécrites, corbeille comprise), `trashed` (combien partent à la corbeille) et `notes` (leurs `id`, `title`, `path`, que `summary` retire, #236 ; une note déjà à la corbeille, elle ou son dossier, y reste sans y figurer ni compter) ; `dry_run` n'écrit rien et répond la même chose |
| `replace_notes` | Le « remplacer partout » de l'app (plan Avancé) : remplace un texte brut, casse comprise, pas une regex, dans toutes les notes du compte hors corbeille (`folders` pour ces dossiers et leurs sous-dossiers, `folders_not` pour les laisser de côté), en une transaction ; les cibles cachées (l'id d'un lien de note `](note:…)`, l'adresse d'un fichier) ne sont pas touchées, les notes verrouillées sont laissées et comptées (`locked`). Répond `notes` et `occurrences` ; `dry_run` compte seulement |
| `note_history` | Les versions antérieures d'une note (sans `version`), ou le texte de l'une d'elles |
| `note_links` | Les liens d'une note, ses rétroliens et les notes qui partagent ses tags ; sans note, les liens cassés de tout le compte |
| `read_file` | Une image (que l'agent voit) ou une pièce jointe citée par une note ; sans fichier, la liste des fichiers |
| `attach_file` | Stocke un fichier envoyé en base64 et rend le markdown qui le cite |
| `export_notes` | Un dossier, des éléments ou tout le compte en fichiers markdown, `[[liens]]` réécrits, chaque note avec son id et sa dernière modification : les 50 premiers fichiers et le total, ou `limit` et `offset`. Le chemin d'un export ne se relit pas toujours (un titre en double y devient « Titre (2) », un « / » un « - ») : l'id, si |
| `import_notes` | Des fichiers markdown en notes, leurs répertoires en dossiers, tout ou rien ; les `[[liens]]` et les liens `[texte](chemin.md)` vers une note de l'import deviennent des liens de notes (pas ceux des notes importées avant la v1.2.0 : les réimporter ou les corriger) |
| `snippets` | Les snippets du compte, nom et contenu |
| `save_snippet` | Crée un snippet, ou remplace celui du même nom, ou le retire avec `delete`, les autres gardés ; répond ce snippet (avec son contenu quand il est retiré) |
| `skills` | Les skills pour les agents propres au compte (pas ceux livrés avec Tide), nom, description et contenu. Plan Advanced |
| `save_skill` | Crée un skill du compte (nom en minuscules, chiffres et tirets, ni en double ni celui d'un skill livré ; `description` obligatoire), ou remplace celui du même nom (sa description gardée si omise), ou le retire avec `delete`, les autres gardés ; répond ce skill. Plan Advanced |
| `saved_searches` | Les recherches enregistrées (dossiers intelligents) du compte, tags par nom et dossiers par chemin ; avec `search` (id, ou nom s'il est unique), les notes qu'elle trouve avec leur chemin : les 50 premières et le total, ou `limit` et `offset`. Plan Normal |
| `save_search` | Crée une recherche enregistrée (tags par nom en `tags`, `tags_any` et `tags_not` comme `search_notes`, dossiers par chemin ou uuid en `folders` et `folders_not`, dates de création et de modification, `text`, `text_not`), ou remplace celle que `search` désigne, ou la retire avec `delete` (ses notes restent), les autres gardées ; répond cette recherche. Plan Normal |

**Les skills.** Les deux serveurs servent l'extension Skills over MCP (SEP-2640) : `skills/list` et `skills/get` annoncent
les skills livrés, `skill://tide/<nom>/SKILL.md` (l'aide des outils par groupe, comme `tide -h` : `browse`, `notes`, `trash`, `files`, `snippets`), et ceux du compte,
`skill://<nom>/SKILL.md` (plan Advanced) ; chaque `SKILL.md` se lit aussi comme une ressource, pour les clients sans
l'extension. Un jeton en lecture seule n'a que les skills livrés qui ne font que lire. Le go-sdk est épinglé sur un
commit de `main`, l'extension n'étant dans aucune release.

**Moins d'outils, des descriptions d'une phrase.** Chaque outil annoncé coûte du contexte à l'agent à chaque
requête. Le test `TestToolListSize` (`cli/cmd-mcp/cmd_test.go`) le mesure : la somme, en JSON, du nom, de la
description et du schéma d'entrée de chaque outil, ce que le client donne au modèle (pas les schémas de sortie). Il
échoue au-delà de 26 outils ou 14 300 octets, pour qu'un ajout se décide en connaissance de cause :
`go test -v -run Size ./cli/cmd-mcp/` affiche les chiffres. Mesuré ainsi le 2026-11-18 (#225) : trente-quatre outils
faisaient 25 585 octets, plus 1 714 de consignes ; les vingt-quatre d'aujourd'hui font 12 424 octets, plus 1 866 de
consignes (−48 % en tout) ; vingt-six à #298 (les skills du compte), 14 194 octets. Les trente et un de #208 faisaient environ 17 Ko, mesurés autrement. Les outils
qui se recouvraient sont fusionnés : `read_note` dans `read_notes` ; `recent_notes` et `duplicate_notes` dans
`search_notes` (`list`) ; `rename_note` et `replace_in_note` dans `edit_note` ; `create_note` et `create_folder` en
`create_item` ; `delete_note` et `delete_folder` en `delete_item` ; `list_trash` dans `list_folder` (`trash`) ;
`delete_snippet` dans `save_snippet` et `delete_search` dans `save_search` (`delete`). Les recettes vont dans les
consignes, une fois.

Restent séparés exprès :

- **Une lecture et une écriture** (`snippets` et `save_snippet`, `skills` et `save_skill`, `saved_searches` et `save_search`, `list_folder` et
  `restore_item`) : un outil qui écrit perd `readOnlyHint`, le client demanderait confirmation pour lire, et un jeton
  en lecture seule ne le recevrait plus du tout.
- **`delete_tag` et `rename_tag`** : renommer n'est pas destructif, supprimer met à la corbeille les notes qui ne
  contenaient que le tag (tous deux ont un `dry_run`).
- **`rename_folder`** : un uuid ne dit pas s'il désigne une note ou un dossier, et le titre d'une note passe par son
  texte (`edit_note` avec `title`).
- **`delete_item` demande `recursive` pour un dossier** : un chemin de dossier donné pour une note est refusé, au lieu
  d'envoyer tout un sous-arbre à la corbeille.

Lister et lire passent par le même outil, un argument vide donnant la liste (`tags`, `note_history`,
`note_links`, `read_file`, `saved_searches`). La création d'un tag seul n'est pas exposée, un tag sans note ne sert
à rien à un agent.

Ils passent par l'API, comme la CLI et l'app : une règle (titre, tags, liens, corbeille, historique,
chiffrement) s'applique pareil des trois côtés.

### Ce qu'il faut savoir avant de le lâcher dessus

- **Une note ou un dossier se désigne par son uuid ou par son chemin** depuis la racine
  (`/Dossier/Note`). Seul `restore_item` exige l'uuid : un élément à la corbeille n'a plus de chemin à
  résoudre. Un chemin qui désigne deux éléments est refusé (`several items at this path, use a uuid`),
  avec l'uuid, le type et la date de dernière modification de chacun.
- **Une branche garde le titre de son original** : son chemin finit par `@` et son numéro dans la famille
  (`/Dossier/Note@2`), unique et jamais réutilisé. Un lien `[[Note]]` mène à l'original, `[[Note@2]]` à
  la branche 2 (sauf si une note s'appelle exactement `Note@2` : `[[Note@2!]]` force alors la branche), une
  branche renommée aussi par son seul titre ; `list=duplicates` ignore les branches.
- **`edit_note` avec `content` écrase.** Rien n'est conservé de l'ancien contenu, l'agent doit lire la note avant. Le
  texte remplacé va dans l'historique de la note comme pour une modification dans l'app (à la première
  modification d'une session d'écriture, puis au moins une fois par heure), d'où `note_history` et
  l'app le ressortent. Les `#tags` du contenu restent, ceux de `tags` s'y ajoutent. Pour seulement
  taguer, `tag_notes` évite de recopier la note (et d'en perdre un bout, le titre compris) ; pour corriger
  un passage ou le titre, `edit_note` avec `old`, `section` ou `title`.
- **Une suppression passe par la corbeille**, d'où `restore_item` la ressort. Mais la corbeille se
  vide d'elle-même passé le délai de rétention du compte (`purgeitems`, lancé par le serveur), sauf si ce compte garde sa corbeille indéfiniment : ce n'est pas un
  filet garanti. Le vidage définitif, lui, n'est pas donné à
  l'agent : il reste à la CLI et à l'app.
- **Un agent réorganise vite.** `delete_item` avec `recursive` envoie tout un sous-arbre à la corbeille en un appel,
  et `move_item` ne demande aucune confirmation. Un client MCP qui demande validation avant chaque
  appel d'outil est la bonne façon de travailler au début. `make backup` avant une grosse
  réorganisation reste la règle.
- **Les fichiers passent par le serveur**, qui les range dans Silo. `attach_file` accepte jusqu'à
  20 Mo, `import_notes` un zip de 200 Mo. `read_file` rend le fichier entier en un bloc, une vidéo
  comprise. `export_notes` ne télécharge pas les images citées : il n'en donne que le chemin.
- **`delete_tag` et `rename_tag` réécrivent le texte des notes**, corbeille comprise, comme la CLI et
  l'app : chaque note changée garde son texte d'avant dans l'historique.
- **`save_snippet` et `save_search` relisent la liste puis la réécrivent en entier**, avec le `updated_at` du compte
  lu : une écriture arrivée entre-temps n'est pas effacée, l'outil relit et refait son changement une fois, puis
  répond l'erreur. L'app, elle, réécrit encore ses listes sans ce contrôle : une page de l'app restée ouverte peut
  effacer le changement d'un agent.
- **Les recherches enregistrées sont du plan Normal** : en dehors, les deux outils répondent
  `saved searches (smart folders) need the Normal plan, which this account does not have`. « Recette ET
  (Végétarien OU Vegan) » s'enregistre en `tags [Recette]` + `tags_any [Végétarien, Vegan]` ; une
  recherche plus ancienne en `tag_mode` `any` se lit en `tags_any`. `save_search` remplace une recherche en entier : un critère non redonné est retiré.
  Une date seule (`2026-01-31`) vaut le début du jour en `*_from`, sa fin en `*_to`, en UTC comme l'app.
- **Ce qui n'est pas exposé** : le graphe complet (`note_links` en donne le voisinage note par note),
  les plans, la gestion des comptes, la création d'un tag seul, le vidage de la corbeille.

### Ce que le client demande avant d'agir

Chaque outil porte des annotations MCP, pour que le client demande confirmation au bon moment
(« autoriser une fois / toujours / refuser ») : c'est lui qui la propose, pas le serveur. Un outil fusionné prend
l'annotation de sa part la plus risquée : `edit_note` est destructif et non idempotent pour tous ses modes, renommer
compris.

- `readOnlyHint` : les lectures (`search_notes`, `read_notes`, `list_folder`, `tags`, `note_history`, `note_links`,
  `read_file`, `export_notes`, `snippets`, `skills`, `saved_searches`), qui ne changent rien.
- `destructiveHint` : ce qui supprime ou écrase (`edit_note`, `replace_notes`, `delete_item`, `delete_tag`,
  `save_snippet`, `save_skill`, `save_search`). Les autres écritures l'ont à `false` : elles ajoutent, déplacent ou renomment.
- `idempotentHint` : un second appel identique ne change rien de plus (`delete_item`, `delete_tag`, `move_item`,
  `rename_folder`, `rename_tag`, `tag_notes`, `restore_item`, `save_snippet`, `save_skill`) ; pas `create_item`, `edit_note` (un
  `new` qui contient `old` le remplacerait encore), `replace_notes`, `attach_file`, `import_notes` ni `save_search`
  (qui crée une nouvelle recherche à chaque appel sans `search`).
- `openWorldHint` à `false` partout : les outils ne touchent qu'aux notes du compte.

## 4. Depuis le téléphone ou ChatGPT : le MCP en HTTP

L'app Claude (téléphone, web, Desktop) et ChatGPT n'appellent pas le serveur MCP depuis l'appareil mais
**depuis leur cloud** : il doit être joignable depuis Internet, Tailscale seul ne suffit pas. Pour ça,
`tide-server serve --mcp-addr <adresse>` sert les mêmes outils en HTTP (transport « streamable HTTP »),
sur une **adresse à part** qui n'a que `/mcp` et la connexion OAuth qui va avec (section suivante).
C'est cette adresse, et elle seule, qu'on ouvre à Internet : l'API et l'app restent derrière Tailscale
ou le proxy habituel.

`compose.prod.yaml` l'active sur le port 8081 du conteneur, publié sur `TIDE_MCP_LISTEN`
(`127.0.0.1:8081` par défaut, donc fermé tant qu'aucun tunnel ne pointe dessus). `--mcp-published`
reçoit cette même adresse : sur le loopback, seul un tunnel local y arrive, et le serveur lit l'adresse
du client dans `X-Forwarded-For` (le délai après les mauvais mots de passe ne bloque que lui).
Si 8081 est déjà pris sur la machine (`address already in use` au démarrage, et le conteneur reste
arrêté), un autre port dans `.env`, `TIDE_MCP_LISTEN=127.0.0.1:8083`, et le tunnel pointe dessus.

### Deux façons de s'authentifier

Chaque requête sur `/mcp` porte `Authorization: Bearer notes_…`. Ce jeton vient de l'une de deux sources :

- **Un jeton d'API**, créé par `tide add token "Claude téléphone" --expires 30d` ou dans Réglages >
  Compte de l'app (montré une seule fois), puis collé dans le client. Pour un client qui accepte un
  en-tête fixe.
- **Une connexion OAuth** : le client ne demande que l'URL, ouvre une page de connexion de Tide, et
  reçoit ses jetons tout seul. Pour ChatGPT, qui n'accepte pas d'en-tête fixe, et pour Claude par
  « Connect ».

Sans jeton, avec un jeton inconnu, expiré ou révoqué, ou avec un jeton de **session**, la réponse est
401 avant tout outil, avec `WWW-Authenticate: Bearer resource_metadata="…"` qui dit au client où se
connecter. Un jeton d'API ou une connexion se révoque à part (`tide remove token <uuid>`, ou Réglages >
Compte) et reste interdit sur les routes du compte (jetons, mot de passe, réglages). L'agent a sinon
tous les droits du compte sur ses notes, comme `tide mcp`, **sauf en lecture seule** : un jeton créé
avec `--read-only` (la case « Lecture seule » de l'app), ou une connexion dont la case « Lecture seule »
a été cochée, ne reçoit que les outils de lecture (ceux à `readOnlyHint`), et l'API lui refuse toute
modification (403). Le serveur ne garde aucune session MCP entre deux requêtes, et ne journalise pas
les jetons.

### La connexion OAuth

Tide est son propre serveur d'autorisation OAuth 2.1, comme le décrit la spécification MCP, sur la
même adresse que `/mcp` :

| Route | Rôle |
|---|---|
| `/.well-known/oauth-protected-resource` | Dit que `/mcp` se connecte auprès de cette adresse (RFC 9728) |
| `/.well-known/oauth-authorization-server` | Les routes ci-dessous et ce qu'elles acceptent (RFC 8414) |
| `/register` | Enregistrement dynamique d'un client (RFC 7591), ouvert à tous |
| `/authorize` | La page de connexion et de consentement |
| `/token` | Échange le code contre des jetons, puis les renouvelle |

Le déroulé, côté utilisateur : on donne l'URL `…/mcp` au client, il ouvre la page de Tide, on y tape le
nom du compte et son mot de passe, on coche « Lecture seule » si on veut, puis « Autoriser ». La page
affiche le nom que le client s'est donné et l'**hôte** où le code repart (`chatgpt.com`, `claude.ai`,
`localhost:…`) : c'est cet hôte qui dit à qui l'accès est donné, le nom peut être n'importe quoi.

- **N'importe quel client** peut s'enregistrer : une URL de retour en `https`, ou en `http` sur
  `localhost` ou `127.0.0.1` (un programme de la machine, comme Claude Code ; le port peut changer à
  chaque connexion). Le client est public : PKCE (`S256`) remplace son secret, un secret envoyé quand
  même est ignoré. Le paramètre `iss` (RFC 9207) est renvoyé, ce qui permet à ChatGPT d'utiliser son
  URL de retour fixe.
- **Les jetons** : un jeton d'accès d'une heure (un jeton d'API, `notes_…`), et un jeton de
  renouvellement de 90 jours, remplacé à chaque usage, qui repart pour 90 jours. Un client utilisé au
  moins une fois tous les trois mois reste donc connecté.
- **La liste** : chaque connexion est une ligne de Réglages > Compte et de `tide show token`, au nom du
  client, marquée OAuth, avec la fin de sa connexion. La révoquer coupe les deux jetons : le client
  doit refaire la connexion.
- **Les mauvais mots de passe** de la page comptent avec ceux de la connexion à l'app, par adresse, en
  base : 30 s d'attente au quatrième d'affilée, puis de plus en plus, jusqu'à une heure, même après un
  redémarrage. La page ne s'affiche pas dans un cadre d'un autre site.
- Rien n'est gardé d'un client enregistré : son identifiant porte son nom et ses URL de retour. Un
  enregistrement ouvert ne remplit donc pas la base.

### L'ouvrir à Internet

Le serveur parle HTTP simple : le tunnel ou le proxy devant fournit le HTTPS. Il doit transmettre le
`Host` reçu : les adresses de la connexion OAuth en sont faites. Trois façons, au choix :

- **Tailscale Funnel**, sur 443 : `tailscale funnel http://127.0.0.1:8081`, puis l'URL
  `https://<machine>.<tailnet>.ts.net/mcp`. Claude ne joint pas un autre port (8443 essayé : « Impossible
  de joindre »), donc l'app doit être servie sur un autre port de la machine (`tailscale serve --https=8282`).
  Sans `--bg`, le funnel reste au premier plan et `Ctrl+C` le referme : de quoi ouvrir le temps d'un essai.
- **Cloudflare Tunnel** : un tunnel dont le service est `http://127.0.0.1:8081`
  (`cloudflared tunnel --url http://127.0.0.1:8081` pour un essai), puis `https://<nom>/mcp`.
- **Un proxy HTTPS** déjà exposé (Caddy, nginx) : les routes `/mcp`, `/.well-known/`, `/register`,
  `/authorize` et `/token` vers `127.0.0.1:8081`, rien d'autre. Le proxy peut limiter `/mcp`,
  `/register` et `/token` aux IP des clients (Anthropic et OpenAI les publient), mais pas `/authorize` :
  c'est le navigateur de l'utilisateur qui l'ouvre.

### Le déclarer dans Claude

Réglages > Connecteurs > « Add custom connector » : l'URL ci-dessus (finie par `/mcp`), rien d'autre,
puis « Connect » : la page de Tide s'ouvre. Claude revient sur `https://claude.ai/api/mcp/auth_callback`.
Le connecteur apparaît ensuite sur le téléphone avec le même compte Claude.

Avec un jeton d'API à la place : dans « Request headers », l'en-tête `Authorization` avec la valeur
`Bearer notes_…`. Anthropic réserve encore ces en-têtes à certaines organisations (bêta) : si la
section n'apparaît pas, c'est OAuth.

### Le déclarer dans ChatGPT

ChatGPT ne propose qu'OAuth ou rien. Réglages > Apps > Avancé > « Developer mode », puis créer une app
(ou connecteur) avec l'URL `…/mcp` et l'authentification OAuth, sans identifiant ni secret de client :
ChatGPT s'enregistre seul, ouvre la page de Tide, et revient sur
`https://chatgpt.com/connector_platform_oauth_redirect`. ChatGPT demande confirmation avant chaque
outil qui écrit (ceux sans `readOnlyHint`). OpenAI ne dit pas clairement quels abonnements ont le
Developer mode et l'écriture (Plus et Pro seraient limités selon certaines sources) : l'essayer sur le
compte.

### N'importe quel autre client

Trois façons, de la plus simple à la plus générale :

1. **Le client lance une commande** (Claude Code, Codex, Cursor, un agent en local) : `tide mcp` en
   stdio, sections 1 et 2. Rien à ouvrir à Internet.
2. **Le client accepte un en-tête** : l'URL `…/mcp` et `Authorization: Bearer notes_…`, un jeton
   d'API (en lecture seule si l'agent n'a qu'à lire).
3. **Le client sait faire OAuth** (MCP « remote » avec connexion) : l'URL `…/mcp` seule. Il trouve le
   reste par le 401 et les `/.well-known`, s'enregistre, ouvre la page de Tide dans le navigateur,
   et renouvelle ses jetons tout seul.

Pour vérifier depuis un terminal, sans client :

```sh
curl -s https://<adresse>/mcp -H 'Authorization: Bearer notes_…' \
  -H 'Content-Type: application/json' -H 'Accept: application/json, text/event-stream' \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/list"}'
curl -s https://<adresse>/.well-known/oauth-authorization-server
```

La liste des outils en JSON : il marche. `401` : le jeton (inconnu, expiré, révoqué, ou une session).
Les métadonnées OAuth en JSON, avec l'adresse `https://` publique : la connexion OAuth est servie.
Rien : le tunnel ou `--mcp-addr`.

## Vérifier que ça marche

Les tests de `cli/cmd-mcp/` (un fichier par domaine, comme le code) branchent un client MCP en mémoire sur le
serveur MCP, lui-même client d'une vraie API sur la base de test. `cmd_test.go` vérifie que les vingt-quatre outils
sont annoncés avec un schéma, une description et leurs annotations — ce que le SDK ne sait pas déduire seul d'une
structure d'arguments mal formée —, que les consignes ne nomment que des outils et arguments annoncés, et le poids de
la liste ; les autres les appellent un à un.

`core/server/mcphttp/mcphttp_test.go` sert les outils en HTTP et vérifie le 401 sans jeton, avec une session, un jeton
inconnu, expiré ou révoqué, puis un aller-retour avec un jeton valide, et les seuls outils de lecture
pour un jeton en lecture seule. `core/server/oauth/oauth_test.go` fait le parcours OAuth d'un client :
métadonnées, enregistrement, page de consentement, échange du code, renouvellement.

```sh
make test ARGS="./cli/cmd-mcp/ ./core/server/mcphttp/ ./core/server/oauth/"
```

Côté client, `claude mcp list` dit si le serveur répond (Codex : `codex mcp list`).

Sans client, on peut lui parler à la main, dans l'environnement que le client lui donnera : la commande
ci-dessous lui envoie l'ouverture du dialogue puis un `search_notes` des notes récentes, en lecture seule. Deux lignes de
JSON en retour : il marche. Rien, ou une erreur : c'est la session ou le serveur.

```sh
{ printf '%s\n' \
  '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"0"}}}' \
  '{"jsonrpc":"2.0","method":"notifications/initialized"}' \
  '{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"search_notes","arguments":{"list":"recent"}}}'
  sleep 3; } | tide mcp
```

Le `sleep` garde l'entrée ouverte le temps des réponses : sans lui, le serveur s'arrête avant d'avoir
répondu.

Quand il échoue, dans l'ordre :

1. **La session** : `tide whoami` sous l'utilisateur Unix qui lance l'agent dit pour quel compte
   et quel serveur il agit. Rien : `tide login <url>` (ou `tide login` seul si le serveur est déjà connu), ou `TIDE_URL` et
   `TIDE_SESSION`.
2. **Le client lui donne-t-il un bloc `env`** avec un `TIDE_URL` ou un `TIDE_SESSION` ? Ils gagnent
   sur le fichier : une valeur périmée masque une session valide (voir le piège, section 1).
3. **Le serveur est-il joignable** depuis la machine de l'agent (Tailscale allumé, URL juste) ?
