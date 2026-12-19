#!/usr/bin/env bash
set -euo pipefail
export LC_ALL=C

die() {
  printf 'VERSION : %s\n' "$*" >&2
  exit 1
}

# Keep the stable tag format aligned with internal/version.Stable.
stable() {
  [[ ${#1} -le 64 && $1 =~ ^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]]
}

read_tag() {
  local mode type blob size raw tag
  read -r mode type blob _ <<< "$1"
  [[ $type == blob && ( $mode == 100644 || $mode == 100755 ) ]] || die 'fichier texte ordinaire requis'
  size=$(git cat-file -s "$blob")
  ((size <= 64)) || die 'fichier trop long'
  # The sentinel preserves trailing line feeds; the byte count also rejects NULs.
  raw=$(git cat-file blob "$blob" && printf .)
  raw=${raw%.}
  tag=v${raw%$'\n'}
  [[ ${#raw} -eq $size ]] && stable "$tag" || die 'une seule version stable sans préfixe attendue (ex. 0.1.0)'
  printf '%s\n' "$tag"
}

newer() {
  local -a candidate previous
  local i a b
  IFS=. read -r -a candidate <<< "${1#v}"
  IFS=. read -r -a previous <<< "${2#v}"
  for i in 0 1 2; do
    a=${candidate[i]} b=${previous[i]}
    [[ $a != "$b" ]] || continue
    [[ ${#a} -gt ${#b} || ( ${#a} -eq ${#b} && $a > $b ) ]]
    return
  done
  return 1
}

candidate_tag() {
  local base=$1 commit=$2 previous current tag older tags existing ref
  git merge-base --is-ancestor "$base" "$commit" || die 'le commit de référence doit être un ancêtre du commit vérifié'
  previous=$(git ls-tree "$base" -- VERSION)
  current=$(git ls-tree "$commit" -- VERSION)
  [[ $current != "$previous" ]] || return 0
  [[ -n $current ]] || die 'la suppression du fichier est interdite'

  tag=$(read_tag "$current")
  if [[ -n $previous ]]; then
    # A mode-only change does not change the version.
    [[ ${current#* } != "${previous#* }" ]] || return 0
    older=$(read_tag "$previous")
    newer "$tag" "$older" || die "$tag doit dépasser la version précédente $older"
  fi

  tags=$(git for-each-ref --format='%(refname:strip=2)' refs/tags)
  while IFS= read -r existing; do
    [[ $existing == "$tag" ]] || continue
    ref="refs/tags/$tag"
    [[ $(git cat-file -t "$ref") == tag && $(git rev-parse "$ref^{commit}") == "$commit" ]] ||
      die "le tag $tag existe déjà mais n’est pas un tag annoté sur $commit"
    printf 'Tag %s déjà créé sur %s ; aucune écriture.\n' "$tag" "$commit" >&2
    return 0
  done <<< "$tags"

  while IFS= read -r existing; do
    stable "$existing" || continue
    newer "$tag" "$existing" || die "$tag doit dépasser le tag stable existant $existing"
  done <<< "$tags"
  printf '%s\n' "$tag"
}

case $# in
  1)
    entry=$(git ls-tree "$1" -- VERSION)
    read_tag "$entry"
    ;;
  2)
    commit=$(git rev-parse --verify "$2^{commit}")
    candidate_tag "$1" "$commit"
    ;;
  *) die "usage : $0 [base] commit" ;;
esac
